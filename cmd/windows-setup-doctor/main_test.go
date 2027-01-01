package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/uniqueopensource/windowssetupdoctor/internal/doctor"
)

func emptyEnv(string) string { return "" }

func emptySavedPaths() (string, string) { return "", "" }

func TestInvalidScanOptions(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--format", "xml"}, "Invalid --format \"xml\". Choose text, json, or html.\n"},
		{[]string{"--source=other"}, "Invalid --source \"other\". Choose current-process or vscode-extension-host.\n"},
		{[]string{"--fail-on", "critical"}, "Invalid --fail-on \"critical\". Choose info, warning, or error.\n"},
		{[]string{"--format", "a\n\x1b\u202eb"}, "Invalid --format \"a\ufffd\ufffd\ufffdb\". Choose text, json, or html.\n"},
		{[]string{"extra"}, "Unexpected argument \"extra\". See --help.\n"},
	} {
		var out, stderr bytes.Buffer
		exit := run(append([]string{"scan"}, tc.args...), &out, &stderr, emptyEnv, emptySavedPaths)
		if exit != 2 || out.Len() != 0 || stderr.String() != tc.want {
			t.Errorf("%q: exit=%d stdout=%q stderr=%q, want exit 2, empty stdout and %q", tc.args, exit, out.String(), stderr.String(), tc.want)
		}
	}
}

func TestCLIProducesJSONAndCanFailOnWarning(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"engines":{"node":">=20"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	exit := run([]string{"scan", "--workspace", dir, "--format", "json", "--fail-on", "warning", "--redact"}, &out, &stderr, emptyEnv, emptySavedPaths)
	if exit != 1 || stderr.Len() != 0 {
		t.Fatalf("exit=%d error=%s", exit, stderr.String())
	}
	var r doctor.Report
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatalf("invalid report: %v", err)
	}
	if r.SchemaVersion != 1 || r.Workspace != "[redacted]" || len(r.Tools) != 4 || len(r.Findings) == 0 || strings.Contains(out.String(), dir) {
		t.Fatalf("unexpected report: %s", out.String())
	}
}

func TestCLIFailOnInfo(t *testing.T) {
	dir := t.TempDir()
	// A directory in place of the manifest produces only informational findings.
	if err := os.Mkdir(filepath.Join(dir, "package.json"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		level string
		exit  int
	}{
		{"", 0},
		{"info", 1},
		{"warning", 0},
		{"error", 0},
	} {
		args := []string{"scan", "--workspace", dir}
		if tc.level != "" {
			args = append(args, "--fail-on", tc.level)
		}
		var out, stderr bytes.Buffer
		exit := run(args, &out, &stderr, emptyEnv, emptySavedPaths)
		if exit != tc.exit || stderr.Len() != 0 || !strings.Contains(out.String(), "PACKAGE_JSON_SKIPPED") {
			t.Errorf("%v exit=%d, want %d: %s %s", args, exit, tc.exit, out.String(), stderr.String())
		}
	}
}

func TestFindingsExitCode(t *testing.T) {
	warning := []doctor.Finding{{Severity: "warning"}}
	withError := []doctor.Finding{{Severity: "info"}, {Severity: "error"}}
	for _, tc := range []struct {
		level    string
		findings []doctor.Finding
		exit     int
	}{
		{"info", nil, 0},
		{"warning", nil, 0},
		{"error", nil, 0},
		{"info", warning, 1},
		{"warning", warning, 1},
		{"error", warning, 0},
		{"", withError, 0},
		{"info", withError, 1},
		{"warning", withError, 1},
		{"error", withError, 1},
	} {
		if exit := findingsExitCode(tc.findings, doctor.Severity(tc.level)); exit != tc.exit {
			t.Errorf("fail-on=%q findings=%+v exit=%d, want %d", tc.level, tc.findings, exit, tc.exit)
		}
	}
}

func TestCLIVersionAndErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		exit int
	}{
		{[]string{"--version"}, 0},
		{[]string{"scan", "--help"}, 0},
		{[]string{"scan", "--format", "xml"}, 2},
		{[]string{"scan", "--source", "unknown"}, 2},
		{[]string{"scan", "--fail-on", "critical"}, 2},
		{[]string{"scan", "--workspace", filepath.Join(t.TempDir(), "missing")}, 2},
		{[]string{"scan", "--editor-python", "relative"}, 2},
	} {
		var out, stderr bytes.Buffer
		if exit := run(tc.args, &out, &stderr, emptyEnv, emptySavedPaths); exit != tc.exit {
			t.Fatalf("%v exit=%d: %s %s", tc.args, exit, out.String(), stderr.String())
		}
	}
}

func TestCLIPackageManagerOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"packageManager":"pnpm@9.0.0"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if exit := run([]string{"scan", "--workspace", dir}, &out, &stderr, emptyEnv, emptySavedPaths); exit != 0 {
		t.Fatalf("exit=%d error=%s", exit, stderr.String())
	}
	if !strings.Contains(out.String(), "Project Node requirements:\npackage.json packageManager: pnpm\n") {
		t.Fatalf("missing manager declaration: %s", out.String())
	}
}

func TestCLIProjectNodeTextAndRedaction(t *testing.T) {
	dir := t.TempDir()
	for file, contents := range map[string]string{
		"package.json":  `{"engines":{"node":">=20","npm":">=10"},"volta":{"node":"22.14.0"}}`,
		".nvmrc":        "22 # current\n",
		".node-version": "22.13.1\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var out, stderr bytes.Buffer
	args := []string{"scan", "--workspace", dir}
	if exit := run(args, &out, &stderr, emptyEnv, emptySavedPaths); exit != 0 {
		t.Fatalf("exit=%d error=%s", exit, stderr.String())
	}
	want := "Project Node requirements:\npackage.json engines.node: >=20\npackage.json engines.npm: >=10\npackage.json volta.node: 22.14.0\n.nvmrc: 22\n.node-version: 22.13.1\n"
	if !strings.Contains(out.String(), want) {
		t.Fatalf("missing project requirements: %s", out.String())
	}
	out.Reset()
	if exit := run(append(args, "--redact"), &out, &stderr, emptyEnv, emptySavedPaths); exit != 0 {
		t.Fatalf("exit=%d error=%s", exit, stderr.String())
	}
	for _, private := range []string{"Project Node requirements:", ">=20", ">=10", "22.14.0", "22.13.1", dir} {
		if strings.Contains(out.String(), private) {
			t.Fatalf("project data in redacted report: %s", out.String())
		}
	}
}

func TestTextReportOnlyPrintsPresentRequirements(t *testing.T) {
	var out bytes.Buffer
	writeText(&out, doctor.Report{})
	if strings.Contains(out.String(), "Project Node requirements:") {
		t.Fatalf("unexpected empty section: %s", out.String())
	}
	out.Reset()
	writeText(&out, doctor.Report{Node: doctor.ProjectNode{NVMRC: "20\n22\x1b"}})
	if !strings.Contains(out.String(), "Project Node requirements:\n.nvmrc: 20�22�\n\nNo findings") {
		t.Fatalf("expected one sanitized requirement before the summary: %q", out.String())
	}
}

func TestTextReportEscapesTerminalAndBidiControls(t *testing.T) {
	var out bytes.Buffer
	r := doctor.Report{Platform: "a", Workspace: "foo\x1b[5m\u202e\nbar", Findings: []doctor.Finding{{Title: "title", Detail: "bad\rline"}}}
	writeText(&out, r)
	if strings.ContainsAny(out.String(), "\u202e\r\x1b") || strings.Contains(out.String(), "\nbar") {
		t.Fatalf("terminal control in report: %q", out.String())
	}
}

func TestCLILTSWildcardWithoutNode(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".nvmrc"), []byte("lts/*\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	args := []string{"scan", "--workspace", dir}
	if exit := run(args, &out, &stderr, emptyEnv, emptySavedPaths); exit != 0 ||
		!strings.Contains(out.String(), "latest long-term support") || !strings.Contains(out.String(), "NODE_NOT_FOUND") ||
		strings.Contains(out.String(), "NODE_PIN_MISMATCH") {
		t.Fatalf("exit=%d stderr=%s report=%s", exit, stderr.String(), out.String())
	}
	out.Reset()
	if exit := run(append(args, "--redact"), &out, &stderr, emptyEnv, emptySavedPaths); exit != 0 ||
		strings.Contains(out.String(), "lts/*") || strings.Contains(out.String(), dir) {
		t.Fatalf("exit=%d stderr=%s redacted=%s", exit, stderr.String(), out.String())
	}
}
