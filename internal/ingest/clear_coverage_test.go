package ingest

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/config"
	"github.com/assaio/assaio/internal/store"
)

// TestClearDecidesWhatAReReadBringsBack: a clear of everything forgets what was read, so a plain
// backfill rebuilds from what is on disk. A time-scoped one prunes, and nothing returns until a full
// re-read asks for it. Either way the sub-agent's work comes back once: as its own turns while its
// transcript exists, as the parent's aggregate when it does not.
func TestClearDecidesWhatAReReadBringsBack(t *testing.T) {
	later := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name        string
		before      time.Time
		agentGone   bool
		plain, full int64
	}{
		{"everything, both transcripts on disk", time.Time{}, false, 1420, 1420},
		{"everything, the sub-agent's transcript gone", time.Time{}, true, 1020, 1020},
		{"history before a date, both transcripts on disk", later, false, 0, 1420},
		{"history before a date, the sub-agent's transcript gone", later, true, 0, 1020},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := newTranscripts(t)
			write(t, tr.parent, parentTurn+parentAggregate)
			write(t, tr.agent, agentTurns)
			tr.run(false)
			if tt.agentGone {
				tr.remove(tr.agent)
			}
			if _, err := tr.st.Clear(context.Background(), tt.before, ""); err != nil {
				t.Fatal(err)
			}
			tr.run(false)
			tr.want("after the clear and a plain backfill", tt.plain)
			tr.run(true)
			tr.want("after a full re-read", tt.full)
		})
	}
}

// TestAnUpgradedStoreReadsItsTranscriptsOnce: the build stamp does not change here, so only the
// migration can make the first backfill read what an earlier build already recorded.
func TestAnUpgradedStoreReadsItsTranscriptsOnce(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	dir := filepath.Join(home, ".claude", "projects", "-home-dev-app")
	write(t, filepath.Join(dir, "s1.jsonl"), parentTurn+parentAggregate)
	write(t, filepath.Join(dir, "s1", "subagents", "agent-X.jsonl"), agentTurns)
	path := filepath.Join(t.TempDir(), "t.db")

	runs := []struct {
		name                 string
		before               func()
		unchanged, coversRow int
	}{
		{"the first backfill", func() {}, 0, 1},
		{"the first after the upgrade", func() { downgrade(t, path) }, 0, 1},
		{"the one after that", func() {}, 2, 1},
	}
	for _, r := range runs {
		r.before()
		st, err := store.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		results, err := Run(ctx, home, st, config.Sources{}, nil, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := results[0].Unchanged; got != r.unchanged {
			t.Errorf("%s: %d transcripts left unread, want %d", r.name, got, r.unchanged)
		}
		covered, err := st.CoveredAgents(ctx, claudeTool)
		if err != nil || len(covered) != r.coversRow {
			t.Errorf("%s: covered = %v (err %v), want %d", r.name, covered, err, r.coversRow)
		}
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// downgrade takes the store back to the schema before covered_subagent, keeping its rows and
// watermarks. The steps go too, so nothing can seed the coverage but a read.
func downgrade(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, stmt := range []string{
		`DROP TABLE covered_subagent`, `DELETE FROM session_step`,
		`DELETE FROM schema_migration WHERE name = '0016_covered_subagent.sql'`,
	} {
		if _, err := db.ExecContext(context.Background(), stmt); err != nil {
			t.Fatal(err)
		}
	}
}
