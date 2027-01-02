package doctor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	// Deliberately not runnable content: diagnosis must work without exec.
	if err := os.WriteFile(p, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func mockWindows() scanner {
	return scanner{goos: "windows", stat: os.Stat, ver: func(p string) (string, string) {
		if filepath.Base(p) == "node.exe" {
			return "20.11.0", "windows-file-version"
		}
		return "", ""
	}, bits: readPEBitness}
}

func hasCode(r Report, code string) bool {
	for _, f := range r.Findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

func requireCodes(t *testing.T, r Report, codes ...string) {
	t.Helper()
	for _, c := range codes {
		if !hasCode(r, c) {
			t.Errorf("expected %s, observed %+v", c, r.Findings)
		}
	}
}

func TestDiagnosesWorkspaceEditorAndPathTogether(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", `{"engines":{"node":">=22 <24"}}`)
	makeFile(t, root, ".nvmrc", "22")
	makeFile(t, root, ".node-version", "20.11.0")
	makeFile(t, root, "requirements.txt", "pytest")
	makeFile(t, root, filepath.Join(".venv", "pyvenv.cfg"), "version = 3.12")
	ep := makeFile(t, root, filepath.Join(".venv", "Scripts", "python.exe"), "not an executable")
	python := makeFile(t, root, filepath.Join("testing only", "python.exe"), "not an executable")
	makeFile(t, root, filepath.Join("second", "python.exe"), "not an executable")
	pip := makeFile(t, root, filepath.Join("pip-tools", "pip.exe"), "not an executable")
	node := makeFile(t, root, filepath.Join("node", "node.exe"), "not an executable")
	npm := makeFile(t, root, filepath.Join("npm", "npm.cmd"), "not an executable")
	path := strings.Join([]string{"relative-path", filepath.Dir(python), filepath.Dir(python), filepath.Dir(pip), filepath.Dir(node), filepath.Dir(npm), filepath.Join(root, "second")}, ";")
	r, err := mockWindows().scan(Options{Workspace: root, EditorPython: ep, Path: path, VirtualEnv: filepath.Join(root, ".venv"), Source: "vscode-extension-host"})
	if err != nil {
		t.Fatal(err)
	}
	if r.SchemaVersion != 1 || len(r.Tools) != 5 || r.Tools[0].Path != python || len(r.Tools[0].Candidates) != 2 || r.Source != "vscode-extension-host" {
		t.Fatalf("incorrect report: %+v", r)
	}
	requireCodes(t, r, "PYTHON_EDITOR_MISMATCH", "PYTHON_MULTIPLE_PATHS", "PYTHON_ENV_PATH_MISMATCH", "PYTHON_PROJECT_VENV_NOT_ACTIVE", "PIP_PATH_MISMATCH", "NODE_PINS_CONFLICT", "NODE_ENGINE_MISMATCH", "NODE_PIN_MISMATCH", "NPM_PATH_MISMATCH")
}

func TestWindowsPythonLauncher(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "requirements.txt", "")
	first := makeFile(t, root, "py.exe", "not an executable")
	second := makeFile(t, root, filepath.Join("other", "py.exe"), "")
	path := root + ";" + filepath.Dir(second)
	r, err := mockWindows().scan(Options{Workspace: root, Path: path})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "PYTHON_LAUNCHER", "PYTHON_NOT_FOUND")
	launcher := r.Tools[len(r.Tools)-1]
	if launcher.Name != "py" || launcher.Path != first || len(launcher.Candidates) != 2 || launcher.Candidates[1] != second {
		t.Fatalf("unexpected launcher: %+v", launcher)
	}
	for _, f := range r.Findings {
		if f.Code == "PYTHON_LAUNCHER" && f.Severity != "info" {
			t.Errorf("unexpected launcher severity: %s", f.Severity)
		}
	}
	redacted := r.Redacted().Tools[len(r.Tools)-1]
	if redacted.Path != "[redacted]" || len(redacted.Candidates) != 1 || redacted.Candidates[0] != "[redacted]" {
		t.Fatalf("redacted launcher: %+v", redacted)
	}
}

func TestMatchingVenvAndNodeAreNotFlagged(t *testing.T) {
	// The temporary folder on macOS is reached through a symlink.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	makeFile(t, root, "package.json", `{"engines":{"node":"^20.9 || >=22"}}`)
	makeFile(t, root, ".node-version", "20.x.x")
	makeFile(t, root, filepath.Join(".venv", "pyvenv.cfg"), "version = 3.12")
	ep := makeFile(t, root, filepath.Join(".venv", "Scripts", "python.exe"), "not an executable")
	makeFile(t, root, filepath.Join(".venv", "Scripts", "pip.exe"), "not an executable")
	node := makeFile(t, root, filepath.Join("node", "node.exe"), "not an executable")
	makeFile(t, root, filepath.Join("node", "npm.cmd"), "not an executable")
	path := strings.Join([]string{filepath.Dir(ep), filepath.Dir(node)}, ";")
	r, err := mockWindows().scan(Options{Workspace: root, EditorPython: ep, Path: path, VirtualEnv: filepath.Join(root, ".venv")})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 0 {
		t.Fatalf("unexpected findings: %+v", r.Findings)
	}
	data, err := json.Marshal(r)
	if err != nil || !strings.Contains(string(data), `"findings":[]`) {
		t.Fatalf("schema: %s, %v", data, err)
	}
}

func TestNodeProjectAcceptsLeadingUTF8BOM(t *testing.T) {
	const bom = "\uFEFF"
	root := t.TempDir()
	makeFile(t, root, "package.json", bom+`{"engines":{"node":">=20"}}`)
	makeFile(t, root, ".nvmrc", bom+"# active LTS\r\n20\r\n")
	makeFile(t, root, ".node-version", bom+"20.11.0\r\n")
	r, err := mockWindows().scan(Options{Workspace: root})
	if err != nil {
		t.Fatal(err)
	}
	if r.Node.Engines != ">=20" {
		t.Errorf("package.json engines.node = %q, want >=20", r.Node.Engines)
	}
	if r.Node.NVMRC != "20" {
		t.Errorf(".nvmrc = %q, want 20", r.Node.NVMRC)
	}
	if r.Node.NodeVersion != "20.11.0" {
		t.Errorf(".node-version = %q, want 20.11.0", r.Node.NodeVersion)
	}
	if hasCode(r, "PACKAGE_JSON_INVALID") {
		t.Errorf("valid package.json flagged as invalid: %+v", r.Findings)
	}
}

func TestNPMEngineIsNotInferredFromLauncher(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", `{"engines":{"npm":" >=10 "}}`)
	makeFile(t, root, "node.exe", "")
	makeFile(t, root, "npm.cmd", "not an executable")
	r, err := mockWindows().scan(Options{Workspace: root, Path: root})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "NPM_VERSION_UNVERIFIED")
	if len(r.Findings) != 1 || r.Findings[0].Severity != "info" || r.Tools[3].Version != "" {
		t.Fatalf("unexpected npm diagnosis: %+v", r)
	}
	if r.Node.NPMEngines != ">=10" || r.Redacted().Node.NPMEngines != "" {
		t.Fatalf("unexpected npm requirement or redaction: %+v", r.Node)
	}
}

func TestNPMEngineWithoutLauncher(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", `{"engines":{"npm":"^10"}}`)
	r, err := mockWindows().scan(Options{Workspace: root})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "NPM_NOT_FOUND")
	if hasCode(r, "NPM_VERSION_UNVERIFIED") {
		t.Fatalf("reported a launcher that was absent: %+v", r.Findings)
	}
}

func TestInvalidNPMEnginePreservesNodeRange(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", `{"engines":{"node":">=22","npm":10}}`)
	makeFile(t, root, "node.exe", "")
	r, err := mockWindows().scan(Options{Workspace: root, Path: root})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "NPM_ENGINE_INVALID", "NODE_ENGINE_MISMATCH")
	if hasCode(r, "NPM_VERSION_UNVERIFIED") {
		t.Fatalf("checked invalid range: %+v", r.Findings)
	}
}

func TestMalformedPackageJSONWithLeadingUTF8BOM(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", "\uFEFF{bad json")
	r, err := mockWindows().scan(Options{Workspace: root})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "PACKAGE_JSON_INVALID")
}

func TestNVMRCComments(t *testing.T) {
	cases := []struct {
		name, contents, wantPin, wantFinding string
	}{
		{"inline", "20 # active LTS", "20", ""},
		{"blank and comment lines", "\r\n# Node version\r\n 20.11.0 # pinned\r\n  # end\r\n", "20.11.0", ""},
		{"only comments", "# Node version pending\n\n # no version\n", "", ""},
		{"mismatch", "22 # target Node", "22", "NODE_PIN_MISMATCH"},
		{"multiple versions", "20\n22 # invalid second pin\n", "20\n22", "NODE_PIN_UNSUPPORTED"},
		{"long comment", "20 # " + strings.Repeat("x", 256), "20", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			makeFile(t, root, ".nvmrc", c.contents)
			node := makeFile(t, root, filepath.Join("node", "node.exe"), "not an executable")
			makeFile(t, root, filepath.Join("node", "npm.cmd"), "not an executable")
			r, err := mockWindows().scan(Options{Workspace: root, Path: filepath.Dir(node)})
			if err != nil {
				t.Fatal(err)
			}
			if r.Node.NVMRC != c.wantPin {
				t.Errorf(".nvmrc = %q, want %q", r.Node.NVMRC, c.wantPin)
			}
			for _, code := range []string{"NODE_PIN_UNSUPPORTED", "NODE_PIN_MISMATCH"} {
				if hasCode(r, code) != (c.wantFinding == code) {
					t.Errorf("unexpected %s result: %+v", code, r.Findings)
				}
			}
		})
	}
}

func TestNVMRCLTSAliases(t *testing.T) {
	for _, tc := range []struct {
		name, pin, other, wantCode, wantDetail string
		mismatch, conflict                     bool
	}{
		{"known matching major", "lts/iron", "20.11", "NODE_LTS_ALIAS", "Node 20", false, false},
		{"known different major", "lts/jod", "20", "NODE_LTS_ALIAS", "Node 22", true, true},
		{"newest named line", "lts/lithium", "26.1", "NODE_LTS_ALIAS", "Node 26", true, false},
		{"rolling alias", "lts/*", "22", "NODE_LTS_ALIAS", "latest long-term support", false, false},
		{"unknown name", "lts/new-name", "22", "NODE_PIN_UNSUPPORTED", "not in", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			makeFile(t, root, ".nvmrc", tc.pin+" # team pin\n")
			makeFile(t, root, ".node-version", tc.other)
			node := makeFile(t, root, filepath.Join("bin", "node.exe"), "not an executable")
			r, err := mockWindows().scan(Options{Workspace: root, Path: filepath.Dir(node)})
			if err != nil {
				t.Fatal(err)
			}
			if r.Node.NVMRC != tc.pin || hasCode(r, "NODE_PINS_CONFLICT") != tc.conflict {
				t.Fatalf("pin=%q findings=%+v", r.Node.NVMRC, r.Findings)
			}
			found, mismatch := false, false
			for _, f := range r.Findings {
				if f.Code == tc.wantCode {
					found = true
					if f.Severity != "info" || !strings.Contains(f.Detail, tc.wantDetail) ||
						!strings.Contains(f.Detail, "out of date") || !strings.Contains(f.Detail, nodeLTSTableDate) {
						t.Errorf("alias message: %+v", f)
					}
				}
				if f.Code == "NODE_PIN_MISMATCH" && strings.Contains(f.Detail, ".nvmrc") {
					mismatch = true
				}
				if f.Code == "NODE_PIN_UNSUPPORTED" && f.Code != tc.wantCode {
					t.Errorf("unexpected unsupported finding: %+v", f)
				}
			}
			if !found || mismatch != tc.mismatch {
				t.Errorf("expected %s, mismatch=%t: %+v", tc.wantCode, tc.mismatch, r.Findings)
			}
		})
	}
}

func TestVoltaNode(t *testing.T) {
	cases := []struct {
		name, volta, engines, nvmrc, nodeVersion string
		conflict, mismatch                       bool
	}{
		{"matching pins", "20.11.0", ">=20 <21", "20", "20.11", false, false},
		{"different nvmrc", "20.11.0", "", "22", "", true, true},
		{"different patch", "20.11.1", "", "20", "20.11.0", true, true},
		{"outside engine range", "20.11.0", "^22", "", "", true, false},
		{"only Volta", "22.0.0", "", "", "", false, true},
		{"unknown range", "20.11.0", "latest", "", "", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			makeFile(t, root, "package.json", `{"volta":{"node":"`+c.volta+`"},"engines":{"node":"`+c.engines+`"}}`)
			if c.nvmrc != "" {
				makeFile(t, root, ".nvmrc", c.nvmrc)
			}
			if c.nodeVersion != "" {
				makeFile(t, root, ".node-version", c.nodeVersion)
			}
			node := makeFile(t, root, filepath.Join("node", "node.exe"), "not an executable")
			r, err := mockWindows().scan(Options{Workspace: root, Path: filepath.Dir(node)})
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(r.Node)
			if err != nil || !strings.Contains(string(data), `"voltaNode":"`+c.volta+`"`) {
				t.Errorf("missing Volta pin in project requirements: %s, %v", data, err)
			}
			if hasCode(r, "NODE_PINS_CONFLICT") != c.conflict || hasCode(r, "NODE_PIN_MISMATCH") != c.mismatch {
				t.Errorf("unexpected findings: %+v", r.Findings)
			}
		})
	}
}

func TestWindowsAppsEntryIsNotProbed(t *testing.T) {
	root := t.TempDir()
	alias := makeFile(t, root, filepath.Join("WindowsApps", "python.exe"), "no exec")
	bin := makeFile(t, root, filepath.Join("real", "python.exe"), "no exec")
	probed := false
	s := mockWindows()
	s.ver = func(p string) (string, string) { probed = true; return "", "" }
	s.bits = func(p string) int { probed = true; return 0 }
	r, err := s.scan(Options{Workspace: root, Path: filepath.Dir(alias) + ";" + filepath.Dir(bin)})
	if err != nil {
		t.Fatal(err)
	}
	if probed {
		t.Fatal("alias version or PE metadata should not be inspected")
	}
	requireCodes(t, r, "PYTHON_WINDOWS_APPS_ALIAS", "PYTHON_MULTIPLE_PATHS")
}

func TestRedactionRemovesPathsAndRawProjectText(t *testing.T) {
	root := t.TempDir()
	unique := "PRIVATETESTFIELD"
	makeFile(t, root, "package.json", `{"engines":{"node":">=22"},"volta":{"node":"20.17.1"}}`)
	makeFile(t, root, ".nvmrc", "lts/"+unique)
	p := makeFile(t, root, filepath.Join(unique, "node.exe"), "not exec")
	r, err := mockWindows().scan(Options{Workspace: root, Path: filepath.Dir(p)})
	if err != nil {
		t.Fatal(err)
	}
	redacted := r.Redacted()
	data, err := json.Marshal(redacted)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{unique, "22", "20.17.1"} {
		if strings.Contains(string(data), private) {
			t.Fatalf("private input retained in report: %s", data)
		}
	}
	if redacted.Tools[2].Path != "[redacted]" || r.Tools[2].Path != p || r.Node.NVMRC == "" {
		t.Fatalf("redaction mutated original or missed path: %+v %+v", redacted, r)
	}
}

func TestExternalLinkedConfigIsNotRead(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	p := makeFile(t, outside, "outside.json", `{"engines":{"node":"999"}}`)
	if err := os.Symlink(p, filepath.Join(root, "package.json")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	r, err := mockWindows().scan(Options{Workspace: root})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "PACKAGE_JSON_SKIPPED")
	if r.Node.Engines != "" {
		t.Fatal("read a config outside the workspace")
	}
}

func TestOversizedConfigNotRead(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", strings.Repeat(" ", maxConfig+1))
	r, err := mockWindows().scan(Options{Workspace: root})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "PACKAGE_JSON_SKIPPED")
}

func TestInvalidManifestDoesNotStopReport(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", "{bad json")
	makeFile(t, root, "requirements.txt", "pytest")
	r, err := mockWindows().scan(Options{Workspace: root})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "PACKAGE_JSON_INVALID", "NODE_NOT_FOUND", "PYTHON_NOT_FOUND")
}

func TestMissingPathFolders(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "GoneTool")
	second := filepath.Join(root, "OldBin")
	denied := filepath.Join(root, "Restricted")
	s := mockWindows()
	s.stat = func(path string) (os.FileInfo, error) {
		if path == denied {
			return nil, os.ErrPermission
		}
		return os.Stat(path)
	}
	path := strings.Join([]string{first, root, denied, first, "relative", second}, ";")
	r, err := s.scan(Options{Workspace: root, Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 2 || r.Findings[0].Code != "PATH_SKIPPED" {
		t.Fatalf("expected skipped and missing PATH findings, got %+v", r.Findings)
	}
	f := r.Findings[1]
	if f.Code != "PATH_MISSING_FOLDERS" || f.Severity != "info" || !strings.Contains(f.Title, "2") || f.Detail != first+"; "+second {
		t.Fatalf("unexpected missing folders: %+v", f)
	}
	redacted := r.Redacted().Findings[1]
	if redacted.Detail != "[redacted]" || redacted.Title != f.Title {
		t.Fatalf("unexpected redacted finding: %+v", redacted)
	}
	for _, dir := range []string{first, second} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("expected %s to remain absent, got %v", dir, err)
		}
	}
}

func TestPathLimitAndRelativeEntries(t *testing.T) {
	d := t.TempDir()
	dirs, limited, skipped := parsePath(strings.Repeat("relative;", maxPathEntries)+d, true)
	if len(skipped) != 1 || skipped[0] != "relative: 512" {
		t.Fatalf("unexpected skipped entries: %v", skipped)
	}
	if !limited || len(dirs) != 0 {
		t.Fatalf("unexpected PATH resolution: %v limit %t", dirs, limited)
	}
	dirs, limited, _ = parsePath(";relative;\""+d+"\";"+d, true)
	if limited || len(dirs) != 1 || dirs[0] != d {
		t.Fatalf("unexpected PATH resolution: %v limit %t", dirs, limited)
	}
}

func TestDeclaredPackageManager(t *testing.T) {
	for _, name := range []string{"npm", "pnpm", "yarn"} {
		t.Run(name, func(t *testing.T) {
			root, bin := t.TempDir(), t.TempDir()
			makeFile(t, root, "package.json", `{"packageManager":"`+name+`@9.0.0"}`)
			makeFile(t, bin, "node.exe", "")
			o := Options{Workspace: root, Path: bin}
			missing, err := mockWindows().scan(o)
			if err != nil {
				t.Fatal(err)
			}
			requireCodes(t, missing, "PACKAGE_MANAGER_NOT_FOUND")
			if hasCode(missing, "NPM_NOT_FOUND") {
				t.Error("unexpected extra npm finding")
			}
			for _, f := range missing.Findings {
				if f.Code == "PACKAGE_MANAGER_NOT_FOUND" && (!strings.Contains(f.Title, name) || !strings.Contains(f.Fix, "Corepack")) {
					t.Errorf("missing guidance: %+v", f)
				}
			}
			launcher := makeFile(t, bin, name+".cmd", "not executable")
			found, err := mockWindows().scan(o)
			if err != nil || hasCode(found, "PACKAGE_MANAGER_NOT_FOUND") || hasCode(found, "NPM_NOT_FOUND") {
				t.Fatalf("unexpected result: %+v, %v", found, err)
			}
			for _, tool := range found.Tools {
				if tool.Name == name && tool.Path == launcher {
					return
				}
			}
			t.Errorf("launcher missing from tools: %+v", found.Tools)
		})
	}
}

func TestPackageManagerNameDoesNotBecomeAPath(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", `{"engines":{"node":"20"},"packageManager":"../other@1"}`)
	r, err := mockWindows().scan(Options{Workspace: root, Path: root})
	if err != nil || r.Node.Engines != "20" || r.Node.PackageManager != "" || hasCode(r, "PACKAGE_MANAGER_NOT_FOUND") {
		t.Fatalf("unexpected result: %+v, %v", r, err)
	}
}

func TestSkippedPathEntriesAreCountedWithoutDisclosingPaths(t *testing.T) {
	root := t.TempDir()
	path := strings.Join([]string{
		"private-relative", "another-relative", "\\\\private-host\\share",
		"%PRIVATE_HOME%\\bin", filepath.Join(root, "%PRIVATE_SDK%"), root, root,
	}, ";")
	r, err := mockWindows().scan(Options{Workspace: root, Path: path})
	if err != nil {
		t.Fatal(err)
	}
	for _, report := range []Report{r, r.Redacted()} {
		found := false
		for _, f := range report.Findings {
			if f.Code == "PATH_SKIPPED" {
				found = true
				if f.Severity != "warning" || f.Title != "Skipped PATH entries (relative: 2, network or non-local: 1, unexpanded: 2)" {
					t.Errorf("unexpected summary: %+v", f)
				}
			}
		}
		if !found {
			t.Error("missing PATH_SKIPPED")
		}
	}
	data, err := json.Marshal(r.Redacted())
	if err != nil || strings.Contains(strings.ToLower(string(data)), "private") {
		t.Errorf("unexpected redacted report: %s (%v)", data, err)
	}
}

func TestStableNodeRangeChecks(t *testing.T) {
	cases := []struct {
		installed, spec string
		match, known    bool
	}{
		{"22.4.1", ">=20 <23", true, true},
		{"23.0.0", ">=20 <23", false, true},
		{"22.4.1", ">= 22.2.0", true, true},
		{"20.4.1", "^18 || ^20.0", true, true},
		{"19.4.1", "^18 || ^20.0", false, true},
		{"22.4.1", "22.4.x", true, true},
		{"22.5.1", "~22.4.0", false, true},
		{"0.3.4", "^0.3.0", true, true},
		{"0.4.0", "^0.3.0", false, true},
		{"0.0.5", "^0.0.4", false, true},
		{"0.9.8", "^0", true, true},
		{"20.5.0", "<=20", true, true},
		{"20.9.9", ">20", false, true},
		{"20.8.1", "18.1.0 - 22.1.0", true, true},
		{"17.99.0", "18 - 20", false, true},
		{"18.0.0", "18 - 20", true, true},
		{"20.19.1", "18 - 20", true, true},
		{"21.0.0", "18 - 20", false, true},
		{"18.1.9", "18.2 - 20.10", false, true},
		{"18.2.0", "18.2.0 - 20.10.0", true, true},
		{"20.10.0", "18.2.0 - 20.10.0", true, true},
		{"20.10.1", "18.2.0 - 20.10.0", false, true},
		{"20.10.9", "18.2  -  20.10", true, true},
		{"20.11.0", "18.2 - 20.10", false, true},
		{"20.11.0", "18.x - 20.x", true, true},
		{"22.0.0", "20 - *", true, true},
		{"22.0.0", "18 - 20 || >=22", true, true},
		{"21.0.0", "18 - 20 || >=22", false, true},
		{"20.8.1", "18 - 20.10.0-rc.1", false, false},
		{"20.8.1", ">=18 - 20", false, false},
		{"20.8.1", "18-20", false, false},
		{"20.8.1", "18 - 20 <21", false, false},
		{"20.8.1", "lts/*", false, false},
		{"22.4.1", ">=22 || >=28.0.0-pre.1", true, true},
		{"20.8.1", ">=22 || >=28.0.0-pre.1", false, false},
		{"22.4.1", "22.x.1", false, false},
	}
	for _, c := range cases {
		t.Run(c.installed+"/"+c.spec, func(t *testing.T) {
			v, _, ok := parseVersion(c.installed, false)
			if !ok {
				t.Fatalf("test invalid")
			}
			got, known := satisfies(v, c.spec)
			if got != c.match || known != c.known {
				t.Fatalf("match %t equal to %t, known %t equal to %t", got, c.match, known, c.known)
			}
		})
	}
}

func TestNodeHyphenRangeChecksInstalledVersionAndVolta(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", `{"engines":{"node":"18 - 20.10"},"volta":{"node":"21.0.0"}}`)
	node := makeFile(t, root, filepath.Join("node", "node.exe"), "not an executable")
	r, err := mockWindows().scan(Options{Workspace: root, Path: filepath.Dir(node)})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "NODE_ENGINE_MISMATCH", "NODE_PINS_CONFLICT")
	if hasCode(r, "NODE_RANGE_UNSUPPORTED") {
		t.Fatal("valid hyphen range reported as unsupported")
	}
}

func TestUnverifiedNodeMetadataDoesNotClaimVersionConflict(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", `{"engines":{"node":">=22"}}`)
	node := makeFile(t, root, filepath.Join("node", "node.exe"), "no metadata")
	s := mockWindows()
	s.ver = func(string) (string, string) { return "", "" }
	r, err := s.scan(Options{Workspace: root, Path: filepath.Dir(node)})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "NODE_VERSION_UNVERIFIED")
	if hasCode(r, "NODE_ENGINE_MISMATCH") {
		t.Fatal("claimed mismatch without usable metadata")
	}
}
