package cli

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/attribution"
	"github.com/assaio/assaio/internal/paths"
	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/usage"
)

func TestEvidenceRendersMatchedAmbiguousAndUnmatched(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo, now := evidenceRepo(t)
	seedEvidenceStore(t, repo, now)

	textOutput := runEvidenceCommand(t, repo, "text")
	for _, want := range []string{
		"candidate coverage: 67% (2/3)", "resolved coverage: 33% (1/3)",
		"sessions: matched 1 · ambiguous 1 · unmatched 1", "layer: output",
		"configured identity (git-config-user-email): applied",
		"session starts: 0 terminal · 0 scripted or SDK · 0 unrecognized · 0 mixed (multiple starts) · 3 with no start this build could read",
		"confidence=medium", "confidence=insufficient",
		"competing-following-commit-candidates", "no-candidate-window-still-open",
		"source=git", "provenance=parsed", "privacy=local-only",
		"do not prove that an AI session caused a commit", "Pull request, review and head-check observations are read only with --github",
	} {
		if !strings.Contains(textOutput, want) {
			t.Fatalf("text output missing %q:\n%s", want, textOutput)
		}
	}
	for _, secret := range []string{"client-secret.go", "ticket SECRET"} {
		if strings.Contains(textOutput, secret) {
			t.Fatalf("text output exposed repository content %q:\n%s", secret, textOutput)
		}
	}

	jsonOutput := runEvidenceCommand(t, repo, "json")
	var doc attribution.Document
	if err := json.Unmarshal([]byte(jsonOutput), &doc); err != nil {
		t.Fatalf("JSON output: %v\n%s", err, jsonOutput)
	}
	if doc.Algorithm != attribution.Algorithm || doc.Summary.Population != 3 || len(doc.Results) != 3 {
		t.Fatalf("JSON document = %#v", doc)
	}
	if doc.Results[0].Status != "ambiguous" || len(doc.Results[0].Candidates) != 2 {
		t.Fatalf("ambiguous result lost candidates: %#v", doc.Results[0])
	}

	dbPath, err := paths.DBPath()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if count, err := st.Count(context.Background()); err != nil || count != 6 {
		t.Fatalf("rerunning evidence changed store: count=%d err=%v", count, err)
	}
}

func TestEvidenceHasNoTeamStoreFlag(t *testing.T) {
	command, _, err := NewRootCmd().Find([]string{"evidence"})
	if err != nil {
		t.Fatal(err)
	}
	if command.Flags().Lookup("db") != nil {
		t.Fatal("evidence exposes --db despite its local-only contract")
	}
}

func TestEvidenceRejectsMemberRows(t *testing.T) {
	rows := []store.SessionRow{{SessionID: "s1", Project: "repo", Member: "member", RepoID: 1}}
	if _, err := evidenceSessions(rows, 1, "repo", "repo"); err == nil {
		t.Fatal("member row was accepted by the local-only evidence adapter")
	}
}

func evidenceRepo(t *testing.T) (string, time.Time) {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "target")
	if err := os.Mkdir(repo, 0o750); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "init", "--initial-branch=main")
	gitIn(t, repo, "config", "user.email", "t@t.test")
	gitIn(t, repo, "config", "user.name", "Test")
	now := time.Now().UTC().Truncate(time.Second)
	path := filepath.Join(repo, "client-secret.go")
	for i, at := range []time.Time{now.Add(-30 * time.Minute), now.Add(-29 * time.Minute)} {
		if err := os.WriteFile(path, []byte{byte('a' + i), '\n'}, 0o600); err != nil {
			t.Fatal(err)
		}
		gitIn(t, repo, "add", "client-secret.go")
		gitCommitAt(t, repo, at, "ticket SECRET")
	}
	return repo, now
}

func gitCommitAt(t *testing.T, repo string, at time.Time, message string) {
	t.Helper()
	//nolint:gosec // test-only git process over a t.TempDir repository
	command := exec.CommandContext(context.Background(), "git", "-C", repo, "commit", "-m", message)
	stamp := at.Format(time.RFC3339)
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, output)
	}
}

// seedEvidenceStore stores three sessions from repo, resolved to it the way ingest resolves them.
func seedEvidenceStore(t *testing.T, repo string, now time.Time) {
	t.Helper()
	dbPath := evidenceDBPath(t)
	seedStoreAt(t, dbPath, evidenceSessionRecords(filepath.Base(repo), repoKeyIn(t, dbPath, repo), now, ""))
}

func evidenceDBPath(t *testing.T) string {
	t.Helper()
	dbPath, err := paths.DBPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureParent(dbPath); err != nil {
		t.Fatal(err)
	}
	return dbPath
}

// evidenceSessionRecords is the matched, ambiguous and unmatched session trio, two turns each,
// labelled project and resolved to key; suffix keeps a second trio's ids apart.
func evidenceSessionRecords(project, key string, now time.Time, suffix string) []usage.Record {
	records := []usage.Record{}
	for _, session := range []struct {
		id         string
		start, end time.Time
	}{
		{"s-ambiguous", now.Add(-2 * time.Hour), now.Add(-time.Hour)},
		{"s-matched", now.Add(-2 * time.Hour), now.Add(-10 * time.Minute)},
		{"s-unmatched", now.Add(-20 * time.Minute), now.Add(-10 * time.Minute)},
	} {
		for turn, timestamp := range []time.Time{session.start, session.end} {
			records = append(records, usage.Record{
				Tool: "claude-code", SessionID: session.id + suffix, Timestamp: timestamp,
				Model: "claude-sonnet-4-5", Project: project, RepoKey: key, Granularity: "turn",
				DedupeKey: session.id + suffix + string(rune('0'+turn)),
			})
		}
	}
	return records
}

// TestEvidenceStatesHowItsSessionsWereStarted: a scripted session can commit, so it stays in the
// population and the split says it is there.
func TestEvidenceStatesHowItsSessionsWereStarted(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo, now := evidenceRepo(t)
	dbPath := evidenceDBPath(t)
	key := repoKeyIn(t, dbPath, repo)
	var records []usage.Record
	for i, starts := range [][2]string{{"cli", "cli"}, {"cli", ""}, {"sdk-py", "sdk-py"}, {"vscode", "vscode"}, {"cli", "exec"}, {"", ""}} {
		// evidenceSessionRecords puts one session's two turns side by side.
		pair := evidenceSessionRecords(filepath.Base(repo), key, now, "-"+string(rune('a'+i)))[:2]
		pair[0].Entrypoint, pair[1].Entrypoint = starts[0], starts[1]
		records = append(records, pair...)
	}
	seedStoreAt(t, dbPath, records)

	var doc attribution.Document
	if err := json.Unmarshal([]byte(runEvidenceCommand(t, repo, "json")), &doc); err != nil {
		t.Fatal(err)
	}
	want := attribution.StartClasses{Terminal: 2, Scripted: 1, Unrecognized: 1, Mixed: 1, Startless: 1}
	if doc.Summary.StartClasses != want || doc.Summary.Population != 6 {
		t.Fatalf("start classes = %+v over %d, want %+v over 6", doc.Summary.StartClasses, doc.Summary.Population, want)
	}
}
