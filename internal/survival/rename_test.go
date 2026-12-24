package survival

import (
	"os"
	"path/filepath"
	"testing"
)

// moveFile renames a tracked file, creating its new directory.
func moveFile(t *testing.T, dir, from, to string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(to)), 0o750); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "mv", from, to)
	runGit(t, dir, "commit", "-m", "move")
}

// TestAMovedFileIsBlamedOnce: a file moved across directories and then edited is named by two
// commits, and its lines must be read once whichever way git spells the move.
func TestAMovedFileIsBlamedOnce(t *testing.T) {
	for _, tt := range []struct{ name, from, to string }{
		{"up a level", "a/b/f.go", "a/f.go"},
		{"down a level", "a/f.go", "a/b/f.go"},
		{"up two levels", "a/b/c/d/f.go", "a/d/f.go"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := newRepo(t)
			if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(tt.from)), 0o750); err != nil {
				t.Fatal(err)
			}
			writeFile(t, dir, tt.from, "1\n2\n3\n4\n5\n6\n7\n8\n")
			runGit(t, dir, "add", tt.from)
			runGit(t, dir, "commit", "-m", "add")
			moveFile(t, dir, tt.from, tt.to)
			writeFile(t, dir, tt.to, "1\n2\n3\n4\n5\n6\n7\n8\n9\n")
			runGit(t, dir, "commit", "-am", "edit")

			res := analyzed(t, dir, 0)
			if res.Surviving > res.GitAdded {
				t.Errorf("Surviving = %d exceeds GitAdded = %d", res.Surviving, res.GitAdded)
			}
			if res.GitAdded != 9 || res.Surviving != 9 || res.Files != 1 {
				t.Errorf("added %d, surviving %d over %d file(s); want 9 and 9 over the one file in HEAD",
					res.GitAdded, res.Surviving, res.Files)
			}
			if res.Unreadable != 1 {
				t.Errorf("Unreadable = %d, want the path the file no longer has", res.Unreadable)
			}
		})
	}
}

// TestADeletedFileStaysInTheDenominator: its lines were added and did not survive, so leaving them
// out would read a window that deleted half its work as one that kept all of it.
func TestADeletedFileStaysInTheDenominator(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, dir, "kept.go", "a\nb\nc\n")
	writeFile(t, dir, "gone.go", "d\n")
	runGit(t, dir, "add", "kept.go", "gone.go")
	runGit(t, dir, "commit", "-m", "add")
	runGit(t, dir, "rm", "gone.go")
	runGit(t, dir, "commit", "-m", "delete")

	res := analyzed(t, dir, 0)
	if res.GitAdded != 4 || res.Surviving != 3 || res.Unreadable != 1 {
		t.Fatalf("added %d, surviving %d, unreadable %d; want 4, 3 and 1", res.GitAdded, res.Surviving, res.Unreadable)
	}
}
