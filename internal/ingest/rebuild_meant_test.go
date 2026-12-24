package ingest

import (
	"os"
	"path/filepath"
	"testing"
)

// TestInputsThisBuildNeverReadAreNotARebuild: the complete transcript this build read is gone from
// disk, so a pass over a cut copy it has never read cannot know it reads every carrier.
func TestInputsThisBuildNeverReadAreNotARebuild(t *testing.T) {
	home := t.TempDir()
	dir := projectDir(filepath.Join(home, ".claude"))
	origin, fork := filepath.Join(dir, "a.jsonl"), filepath.Join(dir, "b.jsonl")
	write(t, origin, forSession("s1", originTurn+editResult))
	st := openStore(t)
	runClaude(t, st, home, Options{})

	if err := os.Remove(origin); err != nil {
		t.Fatal(err)
	}
	write(t, fork, forSession("s2", originTurn))
	r := runClaude(t, st, home, Options{})
	wantFigures(t, st, &r, 3, 0)
	if r.Blocker != "" {
		t.Errorf("blocker = %q on a pass never meant as a rebuild", r.Blocker)
	}
}

func TestAPassMeantAsARebuildNamesWhatBlockedIt(t *testing.T) {
	tests := []struct {
		name string
		// arrange changes the fixture after the first pass and returns the blocker the full pass
		// must name.
		arrange func(t *testing.T, whole, other string) string
	}{
		{"nothing in the way", func(*testing.T, string, string) string { return "" }},
		{"a file under a root the pass does not search", func(t *testing.T, whole, other string) string {
			write(t, filepath.Join(projectDir(other), "b.jsonl"), forSession("s1", originTurn))
			t.Setenv("CLAUDE_CONFIG_DIR", other)
			return whole
		}},
		{"a file that does not open", func(t *testing.T, whole, _ string) string {
			if err := os.Chmod(whole, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(whole, 0o600) })
			if f, err := os.Open(filepath.Clean(whole)); err == nil {
				_ = f.Close()
				t.Skip("this user reads a file with no permission bits")
			}
			return whole
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home, other := t.TempDir(), t.TempDir()
			whole := filepath.Join(projectDir(filepath.Join(home, ".claude")), "a.jsonl")
			write(t, whole, forSession("s1", originTurn+editResult))
			st := openStore(t)
			runClaude(t, st, home, Options{})

			want := tt.arrange(t, whole, other)
			if r := runClaude(t, st, home, Options{Full: true}); r.Blocker != want {
				t.Errorf("blocker = %q, want %q", r.Blocker, want)
			}
			if r := runClaude(t, st, home, Options{}); r.Blocker != "" {
				t.Errorf("a plain pass of the same build names a blocker: %q", r.Blocker)
			}
		})
	}
}
