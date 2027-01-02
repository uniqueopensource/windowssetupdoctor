package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveDisplayedReport(t *testing.T) {
	item, err := decode([]byte(exampleReport))
	if err != nil {
		t.Fatal(err)
	}
	item.Findings[0].Title = "Python \u2014 version"
	path := filepath.Join(t.TempDir(), "setup-\u00e9.txt")
	choose := func() (string, error) { return path, nil }
	for _, private := range []bool{false, true} {
		displayed := render(item, private)
		if err := saveReport(displayed, choose); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != displayed {
			t.Fatalf("private=%v: saved file differs from the display, read error %v", private, err)
		}
	}
}

func TestSaveReportDialog(t *testing.T) {
	if err := saveReport("", func() (string, error) {
		t.Fatal("opened a dialog without a report")
		return "", nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := saveReport("report", func() (string, error) { return "", nil }); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	failure := errors.New("dialog failed")
	if err := saveReport("report", func() (string, error) { return "", failure }); !errors.Is(err, failure) {
		t.Fatalf("dialog error: %v", err)
	}
	if err := saveReport("report", func() (string, error) { return t.TempDir(), nil }); err == nil {
		t.Fatal("writing to a directory should fail")
	}
}
