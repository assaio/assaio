package store

import (
	"context"
	"database/sql"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/usage"
)

func aggregateRow(key string) usage.Record {
	return usage.Record{
		Tool: "claude-code", SessionID: "s1", Timestamp: time.Now().UTC(), Model: "m",
		DedupeKey: key, Granularity: "session", Sidechain: 1,
		InputTokens: 100, OutputTokens: 50,
	}
}

// TestCoverAgentsDropsOnlyTheAggregatesItCovers: the parent transcript summarizes a completed
// sub-agent as one aggregate row, and the sub-agent's own transcript holds the same work per turn.
// An aggregate whose sub-agent is not covered is the only record of that run and must stay, and so
// must a pooled store's copy of a member's: only their own agent knows which turns exist.
func TestCoverAgentsDropsOnlyTheAggregatesItCovers(t *testing.T) {
	ctx := context.Background()
	st := openTempStore(t)
	turn := aggregateRow("msg_1")
	turn.Granularity = "turn"
	elsewhere := aggregateRow("agent:has-turns")
	elsewhere.Tool = "other"
	if _, _, err := st.InsertLocal(ctx, []usage.Record{
		aggregateRow("agent:has-turns"), aggregateRow("agent:no-turns"),
		aggregateRow("alice:agent:has-turns"), turn, elsewhere,
	}); err != nil {
		t.Fatal(err)
	}

	dropped, err := st.CoverAgents(ctx, "claude-code", map[string]time.Time{"has-turns": time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if dropped != 1 {
		t.Fatalf("dropped = %d, want 1", dropped)
	}
	if n := countRows(t, st); n != 4 {
		t.Fatalf("rows left = %d, want 4", n)
	}

	// Remembered, not merely applied: an aggregate that reaches the store later goes too, with
	// nobody naming the sub-agent again.
	if _, _, err := st.InsertLocal(ctx, []usage.Record{aggregateRow("agent:has-turns")}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int64{1, 0} {
		if dropped, err = st.CoverAgents(ctx, "claude-code", nil); err != nil || dropped != want {
			t.Fatalf("CoverAgents(nil) = (%d, %v), want (%d, nil)", dropped, err, want)
		}
	}
	assertCovered(t, st, "claude-code", "has-turns")
}

func TestNothingCoveredDropsNothing(t *testing.T) {
	ctx := context.Background()
	st := openTempStore(t)
	if _, _, err := st.InsertLocal(ctx, []usage.Record{aggregateRow("agent:x")}); err != nil {
		t.Fatal(err)
	}
	if n, err := st.CoverAgents(ctx, "claude-code", nil); err != nil || n != 0 {
		t.Fatalf("CoverAgents(nil) = (%d, %v), want (0, nil)", n, err)
	}
	if n := countRows(t, st); n != 1 {
		t.Fatalf("rows left = %d, want 1", n)
	}
}

func TestForgetCoveredAgentsFollowsTheScopeOfTheClear(t *testing.T) {
	old := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	recent := time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)
	between := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name         string
		before       time.Time
		tool         string
		claude, plug []string
	}{
		{"one tool", time.Time{}, "claude-code", nil, []string{"old", "recent"}},
		{"every tool", time.Time{}, "", nil, nil},
		{"another tool", time.Time{}, "codex", []string{"old", "recent"}, []string{"old", "recent"}},
		{"history before a date", between, "", []string{"recent"}, []string{"recent"}},
		{"one tool's history before a date", between, "claude-code", []string{"recent"}, []string{"old", "recent"}},
		{"a sub-agent with a turn at the cutoff keeps it", recent, "", []string{"recent"}, []string{"recent"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			st := openTempStore(t)
			for _, tool := range []string{"claude-code", "plugin:x"} {
				// The second read of "recent" sees fewer turns, which does not make its newest older.
				for _, seen := range []map[string]time.Time{{"old": old, "recent": recent}, {"recent": old}} {
					if _, err := st.CoverAgents(ctx, tool, seen); err != nil {
						t.Fatal(err)
					}
				}
			}
			tx, err := st.db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := forgetCoveredAgents(ctx, tx, tt.before, tt.tool); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			assertCovered(t, st, "claude-code", tt.claude...)
			assertCovered(t, st, "plugin:x", tt.plug...)
		})
	}
}

// TestMigration0016SeedsFromStoredTurnsOnly: a stored step in a sub-agent's timeline proves its
// turns are here. A recorded path does not, since an empty transcript leaves one too; Claude Code's
// paths are forgotten so the next backfill finds out.
func TestMigration0016SeedsFromStoredTurnsOnly(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v0.39.0.db")
	db, err := sql.Open("sqlite", storeDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	migrateThrough(t, db, "0015_sync_protocol.sql")
	for _, stmt := range []string{
		`INSERT INTO session_step (tool, session_id, timeline, dedupe_key, ts, ordinal, kind, member) VALUES
		    ('claude-code', 's1', '',      'm0', '2026-09-01T09:00:00Z', 1, 'assistant', ''),
		    ('claude-code', 's1', 'kept',  'm1', '2026-09-01T09:00:00Z', 1, 'assistant', ''),
		    ('claude-code', 's1', 'kept',  'm2', '2026-09-01T09:01:00Z', 2, 'assistant', ''),
		    ('claude-code', 's1', 'other', 'm3', '2026-09-01T09:00:00Z', 1, 'assistant', 'alice'),
		    ('codex',       's2', 'fork',  'm4', '2026-09-01T09:00:00Z', 1, 'assistant', '')`,
		`INSERT INTO ingest_file (path, tool, size, mtime_ns, version, ingested_at) VALUES
		    ('/p/s1/subagents/agent-empty.jsonl', 'claude-code', 0, 1, 'v0.39.0', '2026-09-01T09:00:00Z'),
		    ('/p/rollout.jsonl', 'codex', 1, 1, 'v0.39.0', '2026-09-01T09:00:00Z')`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	assertCovered(t, st, "claude-code", "kept")
	assertCovered(t, st, "codex")
	state, err := st.IngestState(ctx, "v0.39.0")
	if _, codex := state["/p/rollout.jsonl"]; err != nil || len(state) != 1 || !codex {
		t.Fatalf("watermarks after the upgrade = %v (err %v), want only codex's kept", state, err)
	}
	var last string
	if err := st.db.QueryRowContext(ctx, `SELECT last_turn FROM covered_subagent`).Scan(&last); err != nil || last != "2026-09-01T09:01:00Z" {
		t.Fatalf("last turn = %q, %v; want the newest step's", last, err)
	}
}

func assertCovered(t *testing.T, st *Store, tool string, want ...string) {
	t.Helper()
	got, err := st.CoveredAgents(context.Background(), tool)
	if err != nil {
		t.Fatal(err)
	}
	if ids := slices.Sorted(maps.Keys(got)); !slices.Equal(ids, want) {
		t.Fatalf("covered sub-agents of %s = %v, want %v", tool, ids, want)
	}
}

func countRows(t *testing.T, st *Store) int64 {
	t.Helper()
	n, err := st.Count(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}
