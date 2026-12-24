package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDoctorPointsAtTheCommandThatEmptiesTheArchive(t *testing.T) {
	for _, tc := range []struct {
		name        string
		moved       bool
		want, avoid string
	}{
		{"default store", false, "clear --all --yes", "no --db"},
		{"another store", true, "no --db", "clear --all --yes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dbPath := seedClearStore(t)
			t.Setenv("HOME", t.TempDir())
			execSQL(t, dbPath, archiveRows)
			if tc.moved {
				t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "elsewhere"))
			}
			out, err := runCommand(t, "doctor", "--db", dbPath)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, "archived:     2 pre-0.12") || !strings.Contains(out, tc.want) {
				t.Errorf("doctor output lacks the archive or %q:\n%s", tc.want, out)
			}
			for _, avoid := range []string{"DROP TABLE", tc.avoid} {
				if strings.Contains(out, avoid) {
					t.Errorf("doctor output contains %q:\n%s", avoid, out)
				}
			}
		})
	}
}
