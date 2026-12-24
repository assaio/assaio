package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// survivalRepo is an empty repository with a local identity, and the store the command opens
// pointed away from the user's own.
func survivalRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir := t.TempDir()
	gitIn(t, dir, "init")
	gitIn(t, dir, "config", "user.email", "t@t.test")
	gitIn(t, dir, "config", "user.name", "Test")
	return dir
}

func commitFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", name)
	gitIn(t, dir, "commit", "-m", "write "+name)
}

// TestSurvivalSaysWhatAnUnblamedFileDoesToTheRate: a deleted file's lines stay in the
// denominator, so the note beside the count must not claim the rate leaves them out.
func TestSurvivalSaysWhatAnUnblamedFileDoesToTheRate(t *testing.T) {
	dir := survivalRepo(t)
	commitFile(t, dir, "kept.go", "a\nb\nc\n")
	commitFile(t, dir, "gone.go", "d\n")
	gitIn(t, dir, "rm", "gone.go")
	gitIn(t, dir, "commit", "-m", "delete")

	got := runSurvivalCmd(t, dir)
	for _, want := range []string{
		"1 files blamed · 1 path(s) missing or unreadable at HEAD. Added lines stay in the total but none count as surviving there. Deletions or failed reads can lower the rate. Renamed files count under the new name",
		"Lines added (git):   4\n",
		"Surviving in HEAD:   3  (75%)\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "outside the rate") {
		t.Errorf("output says the file is outside a rate that counts it:\n%s", got)
	}
}

// TestSurvivalDoesNotRoundALossAway: one line of 300 lost is not full survival.
func TestSurvivalDoesNotRoundALossAway(t *testing.T) {
	dir := survivalRepo(t)
	line := "x\n"
	commitFile(t, dir, "f.txt", strings.Repeat(line, 300))
	commitFile(t, dir, "f.txt", strings.Repeat(line, 299))

	if got := runSurvivalCmd(t, dir); !strings.Contains(got, "Surviving in HEAD:   299  (>99%)\n") {
		t.Fatalf("output rounds a lost line away:\n%s", got)
	}
}

func TestSurvivalStatesItsMeasurementLayer(t *testing.T) {
	dir := survivalRepo(t)
	commitFile(t, dir, "f.txt", "x\n")

	if got := runSurvivalCmd(t, dir); !strings.Contains(got, "  measurement layer:   outcome (directional)") {
		t.Fatalf("output names no measurement layer:\n%s", got)
	}
}
