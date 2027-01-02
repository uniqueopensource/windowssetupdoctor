//go:build windows

package doctor

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func TestPlatformSavedPaths(t *testing.T) {
	system, _ := platformSavedPaths()
	lower := strings.ToLower(system)
	if !strings.Contains(lower, `\system32`) || strings.Contains(lower, "%systemroot%") {
		t.Errorf("want the expanded system PATH, got %q", system)
	}
}

func TestReadsWindowsVersionMetadataWithoutExecuting(t *testing.T) {
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "kernel32.dll")
	if !filepath.IsAbs(path) {
		t.Fatal("Windows SystemRoot is unavailable")
	}
	if !platformLocalPath(path) {
		t.Fatalf("expected a local Windows system folder: %s", path)
	}
	v, source := platformVersion(path)
	if v == "" || source != "windows-file-version" {
		t.Fatalf("could not read Windows file metadata: %q %q", v, source)
	}
}

func TestReadsWindowsBitnessWithoutExecuting(t *testing.T) {
	sysRoot := os.Getenv("SystemRoot")
	if !filepath.IsAbs(sysRoot) {
		t.Fatal("Windows SystemRoot is unavailable")
	}
	sys64 := filepath.Join(sysRoot, "System32", "kernel32.dll")
	wantSys := 64
	if runtime.GOARCH == "386" || runtime.GOARCH == "arm" {
		wantSys = 32
	}
	if got := platformBitness(sys64); got != wantSys {
		t.Fatalf("platformBitness(%s) = %d, want %d", sys64, got, wantSys)
	}
	sys32 := filepath.Join(sysRoot, "SysWOW64", "kernel32.dll")
	if _, err := os.Stat(sys32); err == nil {
		if got := platformBitness(sys32); got != 32 {
			t.Fatalf("platformBitness(%s) = %d, want 32", sys32, got)
		}
	}
	if got := platformBitness(filepath.Join(t.TempDir(), "missing.exe")); got != 0 {
		t.Fatalf("missing file returned %d, want 0", got)
	}

	root := t.TempDir()
	py32 := makeFile(t, root, filepath.Join("py32", "python.exe"), makePEFixture(peMachineI386, peMagic32))
	r32, err := Scan(Options{Workspace: root, Path: filepath.Dir(py32), SavedPaths: func() (string, string) { return "", "" }})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r32, "PYTHON_32BIT")

	py64 := makeFile(t, root, filepath.Join("py64", "python.exe"), makePEFixture(peMachineAMD64, peMagic64))
	r64, err := Scan(Options{Workspace: root, Path: filepath.Dir(py64), SavedPaths: func() (string, string) { return "", "" }})
	if err != nil {
		t.Fatal(err)
	}
	if hasCode(r64, "PYTHON_32BIT") {
		t.Fatalf("64-bit Python triggered PYTHON_32BIT: %+v", r64.Findings)
	}
}

func TestWindowsShortAndLongPathsDoNotCreateSetupMismatches(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project with spaces")
	makeFile(t, root, filepath.Join(".venv", "pyvenv.cfg"), "version = 3.12")
	p := makeFile(t, root, filepath.Join(".venv", "Scripts", "python.exe"), "no executable code")
	makeFile(t, root, filepath.Join(".venv", "Scripts", "pip.exe"), "no executable code")
	longPath, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	input, err := syscall.UTF16PtrFromString(longPath)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, 32768)
	n, err := syscall.GetShortPathName(input, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || n >= uint32(len(buf)) {
		t.Skipf("8.3 names unavailable on the fixture volume: %v", err)
	}
	shortPath := syscall.UTF16ToString(buf[:n])
	if strings.EqualFold(shortPath, longPath) || !strings.ContainsRune(shortPath, '~') {
		t.Skip("8.3 names unavailable on the fixture volume")
	}
	if !samePath(shortPath, longPath, true) {
		t.Fatalf("the same local Python has two spellings: %q, %q", shortPath, longPath)
	}
	if !containsInstallPath(filepath.Dir(filepath.Dir(longPath)), shortPath, true) {
		t.Fatal("8.3 name made the venv look inactive")
	}
	path := filepath.Dir(shortPath) + ";" + filepath.Dir(longPath)
	r, err := mockWindows().scan(Options{Workspace: root, EditorPython: longPath, VirtualEnv: filepath.Dir(filepath.Dir(longPath)), Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 0 {
		t.Fatalf("a spelling difference is not a setup mismatch: %+v", r.Findings)
	}
}
