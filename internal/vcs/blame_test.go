package vcs

import (
	"bytes"
	"context"
	"maps"
	"os/exec"
	"strings"
	"testing"
)

// blameRepo commits f.go twice: five lines, then a rewrite of the middle one, which leaves the
// first commit's lines on both sides of the second's. empty.go has no line to blame.
func blameRepo(t *testing.T) (dir string, first, second string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir = t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "t@t.test")
	runGit(t, dir, "config", "user.name", "Test")

	write(t, dir, "f.go", "package f\n\nconst a = 1\nconst b = 2\nconst c = 3\n")
	write(t, dir, "whole.go", "package f\n")
	write(t, dir, "empty.go", "")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "first")
	first = head(t, dir)

	write(t, dir, "f.go", "package f\n\nconst a = 1\nconst rewritten = \"second-commit-line\"\nconst c = 3\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "second")
	return dir, first, head(t, dir)
}

func head(t *testing.T, dir string) string {
	t.Helper()
	out, err := gitOutput(context.Background(), dir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestBlameCountsTheLinesEachCommitLastTouched(t *testing.T) {
	dir, first, second := blameRepo(t)
	cases := []struct {
		name, path string
		want       map[string]int64
	}{
		{"lines of one commit on both sides of another's", "f.go", map[string]int64{first: 4, second: 1}},
		{"a file one commit wrote whole", "whole.go", map[string]int64{first: 1}},
		{"an empty file", "empty.go", map[string]int64{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Blame(context.Background(), dir, c.path)
			if err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(got, c.want) {
				t.Errorf("Blame(%s) = %v, want %v", c.path, got, c.want)
			}
		})
	}
}

func TestBlameFailsOnAPathGitCannotBlame(t *testing.T) {
	dir, _, _ := blameRepo(t)
	if _, err := Blame(context.Background(), dir, "gone.go"); err == nil {
		t.Error("Blame of a path absent from HEAD returned no error")
	}
}

// TestBlameReceivesNoLineOfTheFile holds the read to its contract: what git writes for the
// blame assaio asks for names commits and line counts, never the content it blamed.
func TestBlameReceivesNoLineOfTheFile(t *testing.T) {
	dir, _, _ := blameRepo(t)
	out, err := gitOutput(context.Background(), dir, blameArgs("f.go")...)
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"second-commit-line", "const a = 1", "package f"} {
		if bytes.Contains(out, []byte(content)) {
			t.Errorf("git's blame output carries the file's content %q", content)
		}
	}
}
