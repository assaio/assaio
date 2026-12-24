package paths

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestClaudeRootHonoursClaudeConfigDir(t *testing.T) {
	home := t.TempDir()
	for _, tc := range []struct {
		name string
		env  string
		want string
	}{
		{name: "unset", want: filepath.Join(home, ".claude", "projects")},
		{name: "set", env: filepath.Join(home, ".claude-work"), want: filepath.Join(home, ".claude-work", "projects")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CLAUDE_CONFIG_DIR", tc.env)
			if got := ClaudeRoot(home); got != tc.want {
				t.Fatalf("ClaudeRoot() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClaudeSettingsSitsBesideTheProjectsItReads(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	if got, want := ClaudeSettings(home), filepath.Join(home, ".claude", "settings.json"); got != want {
		t.Errorf("ClaudeSettings() = %q, want %q", got, want)
	}
	profile := filepath.Join(home, ".claude-work")
	t.Setenv("CLAUDE_CONFIG_DIR", profile)
	if got, want := ClaudeSettings(home), filepath.Join(profile, "settings.json"); got != want {
		t.Errorf("ClaudeSettings() under a profile = %q, want %q", got, want)
	}
}

func TestUnreadClaudeRoots(t *testing.T) {
	for _, tc := range []struct {
		name  string
		dirs  []string
		files []string
		links map[string]string
		roots []string
		want  []string
	}{
		{name: "nothing installed", roots: []string{".claude/projects"}},
		{name: "only the default", dirs: []string{".claude/projects"}, roots: []string{".claude/projects"}},
		{
			name:  "two profiles beside the default",
			dirs:  []string{".claude/projects", ".claude-a/projects", ".claude-b/projects"},
			roots: []string{".claude/projects"},
			want:  []string{".claude-a/projects", ".claude-b/projects"},
		},
		{
			name:  "the default when a profile is read instead",
			dirs:  []string{".claude/projects", ".claude-a/projects"},
			roots: []string{".claude-a/projects"},
			want:  []string{".claude/projects"},
		},
		{
			name:  "every profile configured",
			dirs:  []string{".claude/projects", ".claude-a/projects"},
			roots: []string{".claude/projects", ".claude-a/projects"},
		},
		{
			name:  "not shaped like a config directory",
			dirs:  []string{".claude/projects", ".claude-cache", ".claudette/projects"},
			files: []string{".claude-file/projects"},
			roots: []string{".claude/projects"},
		},
		{
			name:  "a profile linked to a root already read",
			dirs:  []string{".claude/projects", ".claude-a"},
			links: map[string]string{".claude-a/projects": ".claude/projects"},
			roots: []string{".claude/projects"},
		},
		{
			name:  "two names for one unread directory",
			dirs:  []string{".claude/projects", ".claude-a/projects", ".claude-b"},
			links: map[string]string{".claude-b/projects": ".claude-a/projects"},
			roots: []string{".claude/projects"},
			want:  []string{".claude-a/projects"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			at := func(rel string) string { return filepath.Join(home, filepath.FromSlash(rel)) }
			for _, dir := range tc.dirs {
				if err := os.MkdirAll(at(dir), 0o750); err != nil {
					t.Fatal(err)
				}
			}
			for _, file := range tc.files {
				if err := os.MkdirAll(filepath.Dir(at(file)), 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(at(file), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for name, target := range tc.links {
				if err := os.Symlink(at(target), at(name)); err != nil {
					t.Skipf("symlinks are not available here: %v", err)
				}
			}
			var roots, want []string
			for _, root := range tc.roots {
				roots = append(roots, at(root))
			}
			for _, dir := range tc.want {
				want = append(want, at(dir))
			}
			if got := UnreadClaudeRoots(home, roots); !slices.Equal(got, want) {
				t.Fatalf("UnreadClaudeRoots() = %v, want %v", got, want)
			}
		})
	}
}
