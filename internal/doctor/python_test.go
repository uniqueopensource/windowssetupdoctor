package doctor

import (
	"encoding/binary"
	"path/filepath"
	"strings"
	"testing"
)

func TestPythonVersionPin(t *testing.T) {
	for _, tc := range []struct {
		pin, version, want string
	}{
		{"3.12", "3.12.10150.1013", ""},
		{"3.12.10", "3.12.10150.1013", ""},
		{"3.12.0", "3.12.150.1013", ""},
		{"3.8", "3.12.10150.1013", "warning"},
		{"3.12.1", "3.12.10150.1013", "warning"},
		{"3.12", "", "info"},
		{"3.12.1", "3.12.1141.1013", "info"},
		{"3.12.1", "3.12.1.0", "info"},
		{"system", "3.12.10150.1013", "info"},
		{"3.11\n3.12", "3.12.10150.1013", "info"},
	} {
		t.Run(tc.pin+"/"+tc.version, func(t *testing.T) {
			dir := t.TempDir()
			makeFile(t, dir, ".python-version", tc.pin+"\r\n")
			makeFile(t, dir, "python.exe", "fixture")
			s := mockWindows()
			s.ver = func(string) (string, string) { return tc.version, "windows-file-version" }
			r, err := s.scan(Options{Workspace: dir, Path: dir})
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if len(r.Findings) != 0 {
					t.Fatalf("unexpected findings: %+v", r.Findings)
				}
				return
			}
			if len(r.Findings) != 1 || r.Findings[0].Severity != tc.want {
				t.Fatalf("expected one %s, got %+v", tc.want, r.Findings)
			}
			f := r.Findings[0]
			if tc.want == "warning" && (f.Code != "PYTHON_PIN_MISMATCH" ||
				!strings.Contains(f.Detail, tc.pin) || !strings.Contains(f.Detail, "3.12.10")) {
				t.Errorf("missing versions: %+v", f)
			}
			if r.Redacted().Findings[0].Detail != "[redacted]" {
				t.Error("version detail was not redacted")
			}
		})
	}
}

func TestRequiresPython(t *testing.T) {
	for _, tc := range []struct {
		name, contents, version, want string
	}{
		{"range match", "[project]\nrequires-python = \">=3.12,<3.13\"\n", "3.12.10150.1013", ""},
		{"deep key", strings.Repeat("a.", 100000) + "b = 1\n", "3.12.10150.1013", "info"},
		{"deep value", "a = " + strings.Repeat("{b = ", 50000), "3.12.10150.1013", "info"},
		{"range miss", "[project]\nrequires-python = \">=3.99\"\n", "3.12.10150.1013", "warning"},
		{"upper exclusive", "[project]\nrequires-python = '<3.12' # comment\n", "3.12.150.1013", "warning"},
		{"compatible", "[project]\nrequires-python = '~=3.12.1'\n", "3.12.10150.1013", ""},
		{"compatible miss", "[project]\nrequires-python = '~=3.11.1'\n", "3.12.10150.1013", "warning"},
		{"wildcard match", "[project]\nrequires-python = '==3.12.*'\n", "3.12.10150.1013", ""},
		{"wildcard miss", "[project]\nrequires-python = '==3.11.*'\n", "3.12.10150.1013", "warning"},
		{"unknown specifier", "[project]\nrequires-python = '==3.12rc1'\n", "3.12.10150.1013", "info"},
		{"unknown metadata", "[project]\nrequires-python = '>=3.12'\n", "", "info"},
		{"plain equality uses zeros", "[project]\nrequires-python = '==3.12'\n", "3.12.10150.1013", "warning"},
		{"strict greater", "[project]\nrequires-python = '>3.12'\n", "3.12.10150.1013", ""},
		{"compatible minor range", "[project]\nrequires-python = '~=3.11'\n", "3.12.10150.1013", ""},
		{"unsupported alongside mismatch", "[project]\nrequires-python = '>=3.99,!=3.12rc1'\n", "3.12.10150.1013", "info"},
		{"quoted key", "['project']\n'requires-python' = '>=3.99'\n", "3.12.10150.1013", "warning"},
		{"dotted key", "project.requires-python = '>=3.99'\n", "3.12.10150.1013", "warning"},
		{"unknown table", "[tool.poetry]\nrequires-python = '>=3.99'\n", "3.12.10150.1013", ""},
		{"case-sensitive table", "[Project]\nrequires-python = '>=3.99'\n", "3.12.10150.1013", ""},
		{"case-sensitive key", "[project]\nRequires-Python = '>=3.99'\n", "3.12.10150.1013", ""},
		{"wrong type", "[project]\nrequires-python = 42\n", "3.12.10150.1013", "info"},
		{"comment only", "[project]\n# requires-python = '>=3.99'\n", "3.12.10150.1013", ""},
		{"other table", "[tool.example]\nrequires-python = '>=3.99'\n", "3.12.10150.1013", ""},
		{"multiline string", "[project]\ndescription = '''\nrequires-python = '>=3.99'\n'''\nrequires-python = '>=3.12'\n", "3.12.10150.1013", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			makeFile(t, dir, "pyproject.toml", tc.contents)
			makeFile(t, dir, "python.exe", "fixture")
			s := mockWindows()
			s.ver = func(string) (string, string) { return tc.version, "windows-file-version" }
			r, err := s.scan(Options{Workspace: dir, Path: dir})
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if len(r.Findings) != 0 {
					t.Fatalf("unexpected findings: %+v", r.Findings)
				}
				return
			}
			if len(r.Findings) != 1 || r.Findings[0].Severity != tc.want {
				t.Fatalf("expected one %s, got %+v", tc.want, r.Findings)
			}
			code := "PYTHON_REQUIRES_UNVERIFIED"
			if tc.want == "warning" {
				code = "PYTHON_REQUIRES_MISMATCH"
			}
			if r.Findings[0].Code != code {
				t.Errorf("expected %s, got %+v", code, r.Findings[0])
			}
			if r.Redacted().Findings[0].Detail != "[redacted]" {
				t.Error("version detail was not redacted")
			}
		})
	}
}

func TestTooDeep(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		want       bool
	}{
		{"ordinary project", "[project]\nrequires-python = \">=3.12,<3.13\"\n", false},
		{"exact byte limit", strings.Repeat("a", 256<<10), false},
		{"over byte limit", strings.Repeat("a", (256<<10)+1), true},
		{"exact dot limit", strings.Repeat(".", 100), false},
		{"over dot limit", strings.Repeat(".", 101), true},
		{"dots reset on newline", strings.Repeat(".", 100) + "\n" + strings.Repeat(".", 100), false},
		{"exact bracket limit", strings.Repeat("[", 100) + strings.Repeat("]", 100), false},
		{"over bracket limit", strings.Repeat("[", 101), true},
		{"brackets across lines", strings.Repeat("{", 100) + "\n[", true},
		{"closed brackets release budget", strings.Repeat("{", 100) + strings.Repeat("}", 100) + strings.Repeat("[", 100), false},
		{"unmatched closers cannot offset depth", strings.Repeat("}", 100) + strings.Repeat("{", 101), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tooDeep([]byte(tc.data)); got != tc.want {
				t.Fatalf("tooDeep = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPythonShims(t *testing.T) {
	for _, tc := range []struct {
		exts    string
		withExe bool
		want    string
	}{
		{".EXE;.BAT;.CMD", false, "python.bat"},
		{".cmd;.BAT;.exe", true, "python.cmd"},
		{".EXE;.BAT;.CMD", true, "python.exe"},
		{"", false, "python.bat"},
		{".CMD;.BAT", false, "python.cmd"},
	} {
		t.Run(tc.exts+"/"+tc.want, func(t *testing.T) {
			root := t.TempDir()
			shims := filepath.Join(root, "shims")
			bin := filepath.Join(root, "bin")
			makeFile(t, shims, "python.bat", "fixture")
			makeFile(t, shims, "python.cmd", "fixture")
			if tc.withExe {
				makeFile(t, shims, "python.exe", "fixture")
			}
			real := makeFile(t, bin, "python.exe", "fixture")
			s := mockWindows()
			s.ver = func(p string) (string, string) {
				if filepath.Ext(p) != ".exe" {
					t.Fatalf("tried to look up a version for a shim: %s", p)
				}
				return "3.12.10150.1013", "windows-file-version"
			}
			s.bits = func(p string) int {
				if filepath.Ext(p) != ".exe" {
					t.Fatalf("tried to inspect PE headers for a shim: %s", p)
				}
				return 64
			}
			r, err := s.scan(Options{Workspace: root, Path: shims + ";" + bin, PathExt: tc.exts})
			if err != nil {
				t.Fatal(err)
			}
			py := r.Tools[0]
			if py.Path != filepath.Join(shims, tc.want) {
				t.Fatalf("wrong selection: %+v", py)
			}
			shim := tc.want != "python.exe"
			if (py.Evidence == "shim") != shim || (py.Version == "") != shim || hasCode(r, "PYTHON_SHIM") != shim {
				t.Fatalf("wrong evidence: %+v, findings: %+v", py, r.Findings)
			}
			if strings.Contains(tc.exts, ".EXE") && (len(py.Candidates) != 2 || py.Candidates[1] != real) {
				t.Fatalf("lost the later executable: %+v", py.Candidates)
			}
		})
	}
}

func makePEFixture(machine, magic uint16) string {
	buf := make([]byte, 0x80+26)
	buf[0], buf[1] = 'M', 'Z'
	binary.LittleEndian.PutUint32(buf[0x3c:0x40], 0x80)
	copy(buf[0x80:0x84], "PE\x00\x00")
	binary.LittleEndian.PutUint16(buf[0x84:0x86], machine)
	binary.LittleEndian.PutUint16(buf[0x94:0x96], 2)
	binary.LittleEndian.PutUint16(buf[0x98:0x9a], magic)
	return string(buf)
}

func TestPython32Bit(t *testing.T) {
	badOffset := make([]byte, 0x80+26)
	badOffset[0], badOffset[1] = 'M', 'Z'
	binary.LittleEndian.PutUint32(badOffset[0x3c:0x40], 0xffffffff)

	badSig := []byte(makePEFixture(peMachineI386, peMagic32))
	copy(badSig[0x80:0x84], "NE\x00\x00")

	zeroOpt := []byte(makePEFixture(peMachineI386, peMagic32))
	binary.LittleEndian.PutUint16(zeroOpt[0x94:0x96], 0)

	for _, tc := range []struct {
		name, content string
		wantFinding   bool
	}{
		{"32-bit x86", makePEFixture(peMachineI386, peMagic32), true},
		{"32-bit ARMNT", makePEFixture(peMachineARMNT, peMagic32), true},
		{"64-bit AMD64", makePEFixture(peMachineAMD64, peMagic64), false},
		{"64-bit ARM64", makePEFixture(peMachineARM64, peMagic64), false},
		{"mismatched 32-bit machine with PE32+ magic", makePEFixture(peMachineI386, peMagic64), false},
		{"mismatched 64-bit machine with PE32 magic", makePEFixture(peMachineAMD64, peMagic32), false},
		{"non-PE signature", string(badSig), false},
		{"out-of-range PE offset", string(badOffset), false},
		{"missing optional header", string(zeroOpt), false},
		{"non-PE text", "not an executable", false},
		{"truncated DOS header", "MZ\x00\x00", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			exe := makeFile(t, root, filepath.Join("py", "python.exe"), tc.content)
			r, err := mockWindows().scan(Options{Workspace: root, Path: filepath.Dir(exe)})
			if err != nil {
				t.Fatal(err)
			}
			if !tc.wantFinding {
				if hasCode(r, "PYTHON_32BIT") {
					t.Fatalf("unexpected PYTHON_32BIT finding: %+v", r.Findings)
				}
				return
			}
			if len(r.Findings) != 1 {
				t.Fatalf("expected one finding, got %+v", r.Findings)
			}
			f := r.Findings[0]
			if f.Code != "PYTHON_32BIT" || f.Severity != "warning" {
				t.Fatalf("unexpected finding: %+v", f)
			}
			lower := strings.ToLower(f.Detail)
			if !strings.Contains(f.Detail, exe) || !strings.Contains(lower, "pip") || !strings.Contains(lower, "failed building wheel") {
				t.Errorf("detail should name the executable and explain the pip error: %+v", f)
			}
			redacted := r.Redacted().Findings[0]
			if redacted.Detail != "[redacted]" || strings.Contains(redacted.Title, exe) || strings.Contains(redacted.Fix, exe) {
				t.Errorf("finding leaked path after redaction: %+v", redacted)
			}
		})
	}
}
