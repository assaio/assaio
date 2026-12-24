package cli

import (
	"os"
	"strings"
	"testing"
)

func TestClearNamesTheOldestRecordBeforeDeleting(t *testing.T) {
	const forGood = "gone for good"
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"all", []string{"--all"}, "2026-03-04"},
		{"one tool", []string{"--tool", "codex"}, "2026-05-06"},
		{"older than", []string{"--older-than", "0d"}, "2026-03-04"},
		{"nothing in scope", []string{"--tool", "cline"}, ""},
		{"nothing older", []string{"--older-than", "36500d"}, ""},
	} {
		for _, confirmed := range []bool{true, false} {
			name := tc.name + " refused"
			if confirmed {
				name = tc.name + " confirmed"
			}
			t.Run(name, func(t *testing.T) {
				dbPath := seedClearStore(t)
				args := append([]string{"clear"}, tc.args...)
				if confirmed {
					args = append(args, "--yes")
				}
				out, err := runCommand(t, args...)
				if (err == nil) != confirmed {
					t.Fatalf("err = %v with --yes=%v", err, confirmed)
				}
				before, _, _ := strings.Cut(out, "deleted ")
				if tc.want == "" {
					if strings.Contains(before, forGood) {
						t.Errorf("output warns about a scope that holds nothing:\n%s", out)
					}
				} else if !strings.Contains(before, tc.want) || !strings.Contains(before, forGood) {
					t.Errorf("output before the deletion lacks %q or %q:\n%s", tc.want, forGood, out)
				}
				if !confirmed {
					if got, want := countStore(t, dbPath), (clearCounts{records: 2, labels: 2}); got != want {
						t.Errorf("a refused clear left %+v, want %+v", got, want)
					}
				}
			})
		}
	}
}

func TestClearWithoutYesCreatesNoStore(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataDir)
	if _, err := runCommand(t, "clear", "--all"); err == nil {
		t.Fatal("clear ran without --yes")
	}
	if entries, err := os.ReadDir(dataDir); err != nil || len(entries) != 0 {
		t.Fatalf("a refused clear wrote %v (err %v)", entries, err)
	}
}

func TestClearSaysWhenDeletedRecordsComeBack(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{"older than", []string{"--older-than", "0d"}, []string{"appended", "upgrade", "--full"}},
		{"all", []string{"--all"}, []string{"still on disk"}},
		{"one tool", []string{"--tool", "codex"}, []string{"still on disk"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seedClearStore(t)
			out, err := runCommand(t, append([]string{"clear", "--yes"}, tc.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			_, after, _ := strings.Cut(out, "deleted ")
			for _, want := range tc.want {
				if !strings.Contains(after, want) {
					t.Errorf("output after the deletion lacks %q:\n%s", want, out)
				}
			}
		})
	}
}
