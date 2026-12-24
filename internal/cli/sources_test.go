package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/assaio/assaio/internal/config"
	"github.com/assaio/assaio/internal/parser"
)

// TestMain drops the variables that move a tool's log root away from the home directory a test
// sets: a run inside a Claude Code session inherits CLAUDE_CONFIG_DIR, and every test that
// ingests would then read the developer's own logs.
func TestMain(m *testing.M) {
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "COPILOT_HOME"} {
		if err := os.Unsetenv(name); err != nil {
			panic(err)
		}
	}
	os.Exit(m.Run())
}

// doctor scans its own list of sources, which is a second place a new parser has to be wired
// into. Binding it to the matrix means a source can only ever be invisible to doctor by being
// invisible everywhere -- the failure this release exists to make impossible.
func TestScanSourcesCoversExactlyTheMatrix(t *testing.T) {
	scans := scanSources(t.TempDir(), &config.Sources{})
	got := map[string]bool{}
	for i := range scans {
		got[scans[i].tool] = true
	}
	for _, tool := range parser.Tools() {
		if !got[tool] {
			t.Errorf("%s publishes a depth row but doctor never scans for it", tool)
		}
		delete(got, tool)
	}
	for tool := range got {
		t.Errorf("doctor scans for %s, which publishes no depth row", tool)
	}
}

func TestDoctorNamesUnreadClaudeConfigDirectories(t *testing.T) {
	for _, tc := range []struct {
		name       string
		env        string
		configured []string
		unread     []string
	}{
		{name: "default root", unread: []string{".claude-a", ".claude-b"}},
		{name: "one profile configured beside the default", configured: []string{".claude", ".claude-a"}, unread: []string{".claude-b"}},
		{name: "a profile selected by the environment", env: ".claude-a", unread: []string{".claude", ".claude-b"}},
		{name: "all configured", configured: []string{".claude", ".claude-a", ".claude-b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			projects := func(dir string) string { return filepath.Join(home, dir, "projects") }
			for _, dir := range []string{".claude", ".claude-a", ".claude-b"} {
				if err := os.MkdirAll(projects(dir), 0o750); err != nil {
					t.Fatal(err)
				}
			}
			if tc.env != "" {
				t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, tc.env))
			}
			var sources config.Sources
			for _, dir := range tc.configured {
				sources.Claude = append(sources.Claude, projects(dir))
			}
			scans := scanSources(home, &sources)
			line := doctorLine(&scans[0])
			_, note, found := strings.Cut(line, "note: ")
			if len(tc.unread) == 0 {
				if found {
					t.Fatalf("line = %q, want no note when every directory is read", line)
				}
				return
			}
			var want []string
			for _, dir := range tc.unread {
				want = append(want, projects(dir))
			}
			if !strings.Contains(note, "projects directories") {
				t.Errorf("note = %q, must name what its paths are", note)
			}
			if !strings.Contains(note, strings.Join(want, ", ")+"\n") || !strings.Contains(note, "sources.claude") {
				t.Fatalf("note = %q, want exactly %v and the sources.claude key", note, want)
			}
		})
	}
}
