package claude

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCleanupDaysReadsOnlyAStatedPeriod(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       int
		ok         bool
	}{
		{"stated", `{"cleanupPeriodDays": 7}`, 7, true},
		{"zero is a period", `{"cleanupPeriodDays": 0}`, 0, true},
		{"absent", `{"theme": "dark"}`, 0, false},
		{"negative", `{"cleanupPeriodDays": -1}`, 0, false},
		{"malformed", `{"cleanupPeriodDays":`, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if got, ok := cleanupDays(path); got != tc.want || ok != tc.ok {
				t.Errorf("cleanupDays = %d, %v; want %d, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
	if _, ok := cleanupDays(filepath.Join(t.TempDir(), "missing.json")); ok {
		t.Error("a missing file stated a period")
	}
}

// The user's file is the one handed in, so a profile under another config directory answers for
// itself. A managed policy on the machine running the test outranks it, which is the documented
// order, so the source is only asserted when no policy file sets the period.
func TestReadRetentionReadsTheGivenSettingsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"cleanupPeriodDays": 7}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, managed := cleanupDays(managedSettingsPath()); managed {
		t.Skip("this machine's managed policy sets the period")
	}
	if got := ReadRetention(path); got.Days != 7 || got.Source != path {
		t.Errorf("ReadRetention = %+v, want 7 days from %s", got, path)
	}
	if got := ReadRetention(filepath.Join(t.TempDir(), "settings.json")); got.Days != DefaultRetentionDays || got.Source != "" {
		t.Errorf("ReadRetention with no file = %+v, want the default and no source", got)
	}
}
