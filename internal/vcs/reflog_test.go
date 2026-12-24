package vcs

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// divergedClone clones a repository whose main then moves on, and commits once in the clone when
// local names a file. Upstream's new commit changes f.txt, so a local change to it conflicts.
func divergedClone(t *testing.T, local string) (dir, theirs string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	up := t.TempDir()
	runGit(t, up, "init", "--initial-branch=main")
	runGit(t, up, "config", "user.email", "t@t.test")
	runGit(t, up, "config", "user.name", "Test")
	write(t, up, "f.txt", "base\n")
	runGit(t, up, "add", "f.txt")
	runGit(t, up, "commit", "-m", "base")
	dir = filepath.Join(t.TempDir(), "clone")
	runGit(t, up, "clone", up, dir)
	runGit(t, dir, "config", "user.email", "t@t.test")
	runGit(t, dir, "config", "user.name", "Test")

	write(t, up, "f.txt", "theirs\n")
	runGit(t, up, "commit", "-am", "theirs")
	if local != "" {
		write(t, dir, local, "mine\n")
		runGit(t, dir, "add", local)
		runGit(t, dir, "commit", "-m", "mine")
	}
	return dir, gitText(t, up, "rev-parse", "HEAD")
}

// conflictingPull runs a rebasing pull that stops on f.txt, resolves it and continues.
func conflictingPull(t *testing.T, dir string, pull []string) {
	t.Helper()
	//nolint:gosec // test-only git driver over a t.TempDir() path, not user input
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, pull...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if err := cmd.Run(); err == nil {
		t.Fatal("the pull was expected to conflict")
	}
	write(t, dir, "f.txt", "theirs and mine\n")
	runGit(t, dir, "add", "f.txt")
	runGit(t, dir, "-c", "core.editor=true", "rebase", "--continue")
}

// TestMadeHereReadsWhatAPullRecords: git labels a pull's reflog entries with the pull's own
// arguments, so a commit a pull replayed or merged here has to be told from one it only fetched.
func TestMadeHereReadsWhatAPullRecords(t *testing.T) {
	for _, tt := range []struct {
		name      string
		local     string
		pull      []string
		conflicts bool
		wantHead  bool
	}{
		{"rebase with options", "mine.txt", []string{"pull", "-q", "--rebase", "origin", "main"}, false, true},
		{"rebase from configuration", "mine.txt", []string{"-c", "pull.rebase=true", "pull"}, false, true},
		{"rebase with a refspec", "mine.txt", []string{"pull", "--rebase", "origin", "main:refs/heads/copy"}, false, true},
		{"rebase continued after a conflict", "f.txt", []string{"pull", "--rebase", "origin", "main"}, true, true},
		{"merge", "mine.txt", []string{"pull", "--no-rebase", "--no-edit"}, false, true},
		{"merge from configuration", "mine.txt", []string{"-c", "pull.rebase=false", "-c", "core.editor=true", "pull"}, false, true},
		{"fast-forward", "", []string{"pull"}, false, false},
		{"fast-forward with options", "", []string{"pull", "-q", "--rebase", "origin", "main"}, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir, theirs := divergedClone(t, tt.local)
			if tt.conflicts {
				conflictingPull(t, dir, tt.pull)
			} else {
				runGit(t, dir, tt.pull...)
			}
			made, _, err := MadeHere(context.Background(), dir)
			if err != nil {
				t.Fatal(err)
			}
			if head := gitText(t, dir, "rev-parse", "HEAD"); made[head] != tt.wantHead {
				t.Errorf("HEAD made here = %v, want %v; reflog:\n%s", made[head], tt.wantHead, gitText(t, dir, "reflog"))
			}
			if made[theirs] {
				t.Errorf("the pulled commit is read as made here; reflog:\n%s", gitText(t, dir, "reflog"))
			}
		})
	}
}

// TestMadeHereReadsAMergeARebaseRecreated: --rebase=merges ends on a merge commit git writes anew.
func TestMadeHereReadsAMergeARebaseRecreated(t *testing.T) {
	dir, _ := divergedClone(t, "mine.txt")
	runGit(t, dir, "checkout", "-b", "topic", "HEAD^")
	write(t, dir, "topic.txt", "topic\n")
	runGit(t, dir, "add", "topic.txt")
	runGit(t, dir, "commit", "-m", "topic")
	runGit(t, dir, "checkout", "main")
	runGit(t, dir, "merge", "--no-edit", "topic")
	before := gitText(t, dir, "rev-parse", "HEAD")

	runGit(t, dir, "pull", "--rebase=merges")
	made, _, err := MadeHere(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if head := gitText(t, dir, "rev-parse", "HEAD"); head == before || !made[head] {
		t.Errorf("recreated merge made here = %v (moved %v); reflog:\n%s", made[head], head != before, gitText(t, dir, "reflog"))
	}
}
