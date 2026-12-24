package snapshot_test

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/snapshot"
	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/usage"
)

const (
	pricedModel   = "claude-sonnet-4-5-20250929"
	unpricedModel = "house-model-9"

	hiddenBranch  = "feat/hidden-branch"
	hiddenSubpath = "apps/hidden-subpath"
	hiddenPath    = "/Users/someone/work/api"
	keyFirst      = "v1:first-repository-key"
	keySecond     = "v1:second-repository-key"
	keyThird      = "v1:third-repository-key"
	hiddenAgentID = "reviewer-bob"
)

var (
	at    = time.Date(2026, 9, 10, 9, 0, 0, 0, time.UTC)
	since = at.AddDate(0, 0, -30)
	clock = at.Add(24 * time.Hour)
)

// forbidden is every fixture string no export may carry. Each names something the store holds.
func forbidden() []string {
	out := []string{hiddenBranch, hiddenSubpath, hiddenPath, "/Users/", keyFirst, keySecond, keyThird, "v1:", hiddenAgentID}
	for _, batch := range fixtureBatches() {
		for i := range batch {
			out = append(out, batch[i].DedupeKey)
		}
	}
	return out
}

// claudeTurn is a turn of the source that answers everything but reasoning.
func claudeTurn(session, dedupe, key string, minute int) usage.Record {
	return usage.Record{
		Tool: "claude-code", SessionID: session, DedupeKey: dedupe, Model: pricedModel,
		Timestamp: at.Add(time.Duration(minute) * time.Minute), Granularity: "turn", Entrypoint: "cli",
		InputTokens: 1001, OutputTokens: 203, CacheReadTokens: 40007, CacheWriteTokens: 5003, CacheWrite1hTokens: 2001,
		LinesAdded: 40, LinesRemoved: 3, Edits: 2, ToolCalls: 3, ToolReads: 1, ToolWrites: 2,
		Project: "api", RepoKey: key, Subpath: hiddenSubpath, GitBranch: hiddenBranch, Cwd: hiddenPath,
	}
}

// fixtureBatches is one window holding every population a total can leave out. The batches are
// separate writes: the second read of one aggregate from another repository is what makes a
// stored row ambiguous.
func fixtureBatches() [][]usage.Record {
	first := claudeTurn("s-first", "raw-first-1", keyFirst, 0)
	first.Skill = "code-review"
	second := claudeTurn("s-second", "raw-second-1", keySecond, 1)
	unpriced := claudeTurn("s-third", "raw-third-1", keyThird, 2)
	unpriced.Model, unpriced.Project = unpricedModel, "lab"
	old := claudeTurn("s-old", "raw-old-1", keyFirst, 0)
	old.Timestamp = since.Add(-time.Hour)

	aggregate := claudeTurn("s-shared", "agent:"+hiddenAgentID, keyFirst, 3)
	aggregate.Granularity, aggregate.Agent, aggregate.Sidechain = "session", "explorer", 1
	other := aggregate
	other.RepoKey = keySecond

	codex := usage.Record{
		Tool: "codex", SessionID: "s-codex", DedupeKey: "raw-codex-1", Model: "gpt-5",
		Timestamp: at.Add(4 * time.Minute), Granularity: "turn", Project: "api", GitBranch: hiddenBranch,
		InputTokens: 777, OutputTokens: 55, CacheReadTokens: 1234, ReasoningTokens: 21,
		LinesAdded: 9, Edits: 1, ToolCalls: 1, ToolWrites: 1, ToolErrors: 1,
	}
	agy := usage.Record{
		Tool: "agy", SessionID: "s-agy", DedupeKey: "raw-agy-1", Granularity: "turn",
		Timestamp: at.Add(5 * time.Minute), ToolCalls: 1, ToolOther: 1,
	}
	plugin := usage.Record{
		Tool: "plugin:mine", SessionID: "s-plugin", DedupeKey: "raw-plugin-1", Model: pricedModel,
		Timestamp: at.Add(6 * time.Minute), Granularity: "session",
		InputTokens: 10, OutputTokens: 20, CacheWriteTokens: 300,
	}
	return [][]usage.Record{{first, second, unpriced, old, aggregate, codex, agy, plugin}, {other}}
}

func fixtureSteps() []usage.Step {
	step := func(timeline, dedupe string, ordinal int64, kind, outcome string, target int64) usage.Step {
		return usage.Step{
			Tool: "claude-code", SessionID: "s-first", Timeline: timeline, DedupeKey: dedupe,
			Timestamp: at, Ordinal: ordinal, Kind: kind, Outcome: outcome, Model: pricedModel, TargetRef: target,
		}
	}
	return []usage.Step{
		step("", "raw-step-1", 1, usage.StepAssistant, "", 0),
		step("", "raw-step-2", 2, usage.StepEdit, usage.OutcomeOK, 1),
		step(hiddenAgentID, "raw-step-3", 1, usage.StepRead, usage.OutcomeError, 2),
	}
}

func fixtureStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "assaio.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	for _, batch := range fixtureBatches() {
		reread(t, st, batch...)
	}
	ctx := context.Background()
	if _, err := st.InsertSteps(ctx, fixtureSteps()); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordSourceRun(ctx, []store.SourceRun{
		{Tool: "claude-code", RanAt: at, Discovered: 9, Parsed: 9, Records: 8, Skipped: 5},
		{Tool: "claude-code", RanAt: clock, Discovered: 9, Parsed: 2, Records: 1, Skipped: 3},
		{Tool: "gemini-cli", RanAt: at},
	}); err != nil {
		t.Fatal(err)
	}
	return st
}

// reread writes recs the way ingest writes a session file, correcting the rows already stored.
func reread(t *testing.T, st *store.Store, recs ...usage.Record) {
	t.Helper()
	if _, _, err := st.InsertLocal(context.Background(), recs); err != nil {
		t.Fatal(err)
	}
}

func export(t *testing.T, st *store.Store, steps bool) []byte {
	t.Helper()
	snap, err := snapshot.Take(context.Background(), st, &snapshot.Options{
		Since: since, Now: clock, Build: "test", Steps: steps,
	})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := snap.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func exportConsumed(t *testing.T, st *store.Store) *consumed {
	t.Helper()
	c, err := consume(export(t, st, false))
	if err != nil {
		t.Fatal(err)
	}
	return c
}
