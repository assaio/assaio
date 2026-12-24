package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/attribution"
)

const (
	cloneAddress    = "clone-owner@assaio.test"
	teammateAddress = "teammate@elsewhere.test"
)

// identityRepo holds one commit under the clone's configured address and one a teammate wrote, a
// minute apart, both after the s-ambiguous session of evidenceSessionRecords ended.
func identityRepo(t *testing.T) (string, time.Time) {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "target")
	if err := os.Mkdir(repo, 0o750); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "init", "--initial-branch=main")
	gitIn(t, repo, "config", "user.email", cloneAddress)
	gitIn(t, repo, "config", "user.name", "Clone Owner")
	now := time.Now().UTC().Truncate(time.Second)
	for i, c := range []struct {
		at     time.Time
		author string
	}{{now.Add(-30 * time.Minute), cloneAddress}, {now.Add(-29 * time.Minute), teammateAddress}} {
		if err := os.WriteFile(filepath.Join(repo, "work.go"), []byte{byte('a' + i), '\n'}, 0o600); err != nil {
			t.Fatal(err)
		}
		gitIn(t, repo, "add", "work.go")
		//nolint:gosec // test-only git process over a t.TempDir repository
		command := exec.CommandContext(context.Background(), "git", "-C", repo, "commit", "-m", "work")
		stamp := c.at.Format(time.RFC3339)
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp, "GIT_AUTHOR_EMAIL="+c.author)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git commit: %v\n%s", err, output)
		}
	}
	return repo, now
}

func runEvidenceWith(t *testing.T, repo string, args ...string) string {
	t.Helper()
	root := NewRootCmd()
	var output, notes bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&notes)
	root.SetArgs(append([]string{"evidence", "--repo", repo, "--since", "30d"}, args...))
	if err := root.Execute(); err != nil {
		t.Fatalf("evidence: %v", err)
	}
	return output.String() + notes.String()
}

func resultFor(t *testing.T, doc *attribution.Document, session string) *attribution.Result {
	t.Helper()
	for i := range doc.Results {
		if doc.Results[i].Session.ID == session {
			return &doc.Results[i]
		}
	}
	t.Fatalf("no result for %s", session)
	return nil
}

func TestEvidenceSetsAsideACommitWrittenUnderAnotherIdentity(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo, now := identityRepo(t)
	seedEvidenceStore(t, repo, now)

	var doc attribution.Document
	out := runEvidenceWith(t, repo, "--format", "json")
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("JSON output: %v\n%s", err, out)
	}
	want := attribution.IdentityCounts{}
	if doc.Algorithm != attribution.Algorithm || doc.ConfiguredIdentity.Basis != attribution.IdentityConfigured ||
		doc.ConfiguredIdentity.Applied == nil || *doc.ConfiguredIdentity.Applied != want {
		t.Fatalf("algorithm %s, identity %+v %+v", doc.Algorithm, doc.ConfiguredIdentity, doc.ConfiguredIdentity.Applied)
	}
	following := resultFor(t, &doc, "s-ambiguous")
	if following.Status != "matched" || following.Confidence != "low" || len(following.Candidates) != 1 ||
		following.Candidates[0].Identity != "configured" || len(following.Alternatives) != 1 ||
		following.Alternatives[0].Identity != "other" {
		t.Fatalf("the session followed by its own commit and a teammate's: %+v", following)
	}

	var blind attribution.Document
	out = runEvidenceWith(t, repo, "--format", "json", "--no-identity")
	if err := json.Unmarshal([]byte(out), &blind); err != nil {
		t.Fatalf("JSON output: %v\n%s", err, out)
	}
	following = resultFor(t, &blind, "s-ambiguous")
	if blind.ConfiguredIdentity.Basis != attribution.IdentityDisabled || blind.ConfiguredIdentity.Applied != nil ||
		following.Status != "ambiguous" || len(following.Candidates) != 2 || following.Candidates[0].Identity != "" {
		t.Fatalf("--no-identity: identity %+v, result %+v", blind.ConfiguredIdentity, following)
	}
}

func TestEvidenceNeverPrintsAnAuthorAddress(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo, now := identityRepo(t)
	seedEvidenceStore(t, repo, now)
	for _, args := range [][]string{{"--format", "text"}, {"--format", "json"}, {"--format", "text", "--no-identity"}} {
		out := runEvidenceWith(t, repo, args...)
		for _, address := range []string{cloneAddress, teammateAddress, "assaio.test", "elsewhere.test"} {
			if strings.Contains(out, address) {
				t.Fatalf("evidence %v printed an author address (%s):\n%s", args, address, out)
			}
		}
	}
}

func TestEvidenceSaysWhenTheCloneHasNoIdentityToCompare(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	repo, now := identityRepo(t)
	gitIn(t, repo, "config", "--unset", "user.email")
	seedEvidenceStore(t, repo, now)

	out := runEvidenceWith(t, repo, "--format", "text")
	if !strings.Contains(out, "configured identity (not-configured): not applied") {
		t.Fatalf("text does not say no identity was compared:\n%s", out)
	}
	if strings.Contains(out, "identity=") {
		t.Fatalf("a commit is placed against an identity that does not exist:\n%s", out)
	}
}
