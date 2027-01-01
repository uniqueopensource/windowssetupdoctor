package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIHTMLReport(t *testing.T) {
	dir := t.TempDir()
	manifest := `{"engines":{"node":"<script>private & value</script>"}}`
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"scan", "--workspace", dir, "--format", "html", "--fail-on", "warning"}
	var out, stderr bytes.Buffer
	if exit := run(args, &out, &stderr, emptyEnv, emptySavedPaths); exit != 1 || stderr.Len() != 0 {
		t.Fatalf("exit=%d error=%s", exit, stderr.String())
	}
	for _, want := range []string{"<!doctype html>", "Windows Setup Doctor", "current-process", "NODE_NOT_FOUND",
		"Next:", "engines.node", "&lt;script&gt;private &amp; value&lt;/script&gt;", "</html>"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
	for _, unexpected := range []string{"<script", "<link", " src="} {
		if strings.Contains(out.String(), unexpected) {
			t.Errorf("unexpected %q in %s", unexpected, out.String())
		}
	}

	out.Reset()
	if exit := run(append(args, "--redact"), &out, &stderr, emptyEnv, emptySavedPaths); exit != 1 || stderr.Len() != 0 {
		t.Fatalf("exit=%d error=%s", exit, stderr.String())
	}
	if !strings.Contains(out.String(), "[redacted]") || !strings.Contains(out.String(), "NODE_NOT_FOUND") {
		t.Errorf("missing redacted finding in %s", out.String())
	}
	for _, private := range []string{dir, "current-process", "Project Node requirements", "private"} {
		if strings.Contains(out.String(), private) {
			t.Errorf("project data in redacted report: %s", out.String())
		}
	}
}

func TestCLIHTMLWriteError(t *testing.T) {
	var stderr bytes.Buffer
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	args := []string{"scan", "--workspace", t.TempDir(), "--format", "html"}
	if exit := run(args, w, &stderr, emptyEnv, emptySavedPaths); exit != 2 || !strings.Contains(stderr.String(), "Could not write") {
		t.Errorf("exit=%d error=%s", exit, stderr.String())
	}
}
