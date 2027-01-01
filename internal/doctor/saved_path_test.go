package doctor

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestSavedPathTerminalAdvice(t *testing.T) {
	workspace := t.TempDir()
	base := t.TempDir()
	installed := t.TempDir()
	sessionOnly := t.TempDir()
	// Keep the dot component in the input so the scanner has to normalize it.
	variant := func(dir string) string {
		return ` "` + strings.ToUpper(dir) + string(filepath.Separator) + `.` + string(filepath.Separator) + `" `
	}

	for _, tc := range []struct {
		name, process, system, user string
		wantAdvice                  bool
	}{
		{"new system folder", base, base + ";" + installed, "", true},
		{"new user folder", base, base, installed, true},
		{"same new folder in both scopes", base, installed, variant(installed), true},
		{"already inherited in different order and spelling", installed + ";" + base, variant(base), variant(installed) + ";" + base, false},
		{"extra process folder", base + ";" + sessionOnly, base, "", false},
		{"empty saved paths", base, "", "", false},
		{"skipped saved entries", base, `relative;\\server\share`, `%UNKNOWN_HOME%\bin`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := mockWindows().scan(Options{
				Workspace:  workspace,
				Path:       tc.process,
				SavedPaths: func() (system, user string) { return tc.system, tc.user },
			})
			if err != nil {
				t.Fatal(err)
			}
			var matches []Finding
			for _, f := range r.Findings {
				if f.Code == "PATH_STALE_PROCESS" {
					matches = append(matches, f)
				}
			}
			if !tc.wantAdvice {
				if len(matches) != 0 {
					t.Errorf("unexpected terminal advice: %+v", matches)
				}
				return
			}
			if len(matches) != 1 {
				t.Fatalf("want one PATH_STALE_PROCESS finding, got %+v", r.Findings)
			}
			finding := matches[0]
			if !strings.EqualFold(finding.Detail, installed) {
				t.Errorf("want only %q in finding detail, got %q", installed, finding.Detail)
			}
			if !strings.Contains(strings.ToLower(finding.Fix), "open a new terminal") {
				t.Errorf("want advice to open a new terminal, got %q", finding.Fix)
			}
		})
	}
}

func TestSavedPathProcessEntryLimit(t *testing.T) {
	base, installed := t.TempDir(), t.TempDir()
	// Repeated entries count toward the limit before deduplication.
	o := Options{
		Workspace:  t.TempDir(),
		Path:       strings.Repeat(base+";", maxPathEntries-1) + base,
		SavedPaths: func() (string, string) { return base, installed },
	}
	r, err := mockWindows().scan(o)
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "PATH_STALE_PROCESS")
	if hasCode(r, "PATH_LIMIT") {
		t.Error("exactly maxPathEntries should fit")
	}

	// The saved folder is present just beyond the inspected entries.
	o.Path += ";" + installed
	r, err = mockWindows().scan(o)
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "PATH_LIMIT")
	if hasCode(r, "PATH_STALE_PROCESS") {
		t.Error("truncated process PATH should not trigger terminal advice")
	}
}

func TestSavedPathRedaction(t *testing.T) {
	installed := filepath.Join(t.TempDir(), "private-tool-folder")
	r, err := mockWindows().scan(Options{
		Workspace:  t.TempDir(),
		Path:       t.TempDir(),
		SavedPaths: func() (string, string) { return "", installed },
	})
	if err != nil {
		t.Fatal(err)
	}
	redacted := r.Redacted()
	requireCodes(t, redacted, "PATH_STALE_PROCESS")
	for _, f := range redacted.Findings {
		if f.Code == "PATH_STALE_PROCESS" && f.Detail != "[redacted]" {
			t.Errorf("unexpected redacted detail %q", f.Detail)
		}
	}
	data, err := json.Marshal(redacted)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), filepath.Base(installed)) {
		t.Errorf("saved folder leaked into redacted report: %s", data)
	}
}
