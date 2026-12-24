package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/usage"
)

func TestSnapshotReadsTheRepositoryClaimAsStored(t *testing.T) {
	st := openTempStore(t)
	aggregate := func(label, key, id string) usage.Record {
		return repoRecord("claude-code", "s", label, key, "agent:"+id)
	}
	insertLocal(
		t, st,
		repoRecord("claude-code", "s", "api", "k1", "placed"),
		repoRecord("claude-code", "s", "api", "", "unplaced"),
		aggregate("api", "k1", "two-repositories"),
		aggregate("api", "k1", "two-projects"),
	)
	insertLocal(t, st, aggregate("api", "k2", "two-repositories"), aggregate("web", "k3", "two-projects"))
	// A conflict recorded before rows carried a repository left repo_id at its default.
	if _, err := st.db.ExecContext(context.Background(),
		`UPDATE usage_record SET repo_id = 0 WHERE dedupe_key = 'agent:two-projects'`); err != nil {
		t.Fatal(err)
	}

	got, err := st.Snapshot(context.Background(), time.Time{}, false)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct{ resolved, ambiguous bool }{
		"placed": {resolved: true}, "unplaced": {},
		"agent:two-repositories": {ambiguous: true}, "agent:two-projects": {ambiguous: true},
	}
	if len(got.Usage) != len(want) {
		t.Fatalf("records = %d, want %d", len(got.Usage), len(want))
	}
	for i := range got.Usage {
		r := &got.Usage[i]
		if w := want[r.DedupeKey]; (r.RepoID > 0) != w.resolved || r.Ambiguous != w.ambiguous {
			t.Errorf("%s = repository %d ambiguous %v, want %+v", r.DedupeKey, r.RepoID, r.Ambiguous, w)
		}
	}
}

func TestSnapshotNeverReadsTheBranchOrSubpath(t *testing.T) {
	st := openTempStore(t)
	r := repoRecord("claude-code", "s", "api", "k1", "1")
	r.GitBranch, r.Subpath = "feat/x", "apps/x"
	insertLocal(t, st, r)
	got, err := st.Snapshot(context.Background(), time.Time{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if u := got.Usage[0]; u.GitBranch != "" || u.Subpath != "" || u.RepoKey != "" {
		t.Errorf("snapshot row carries branch %q, subpath %q, key %q", u.GitBranch, u.Subpath, u.RepoKey)
	}
}

func TestSnapshotWindowAndSteps(t *testing.T) {
	st := openTempStore(t)
	at := time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	insertLocal(t, st, repoRecord("claude-code", "s", "api", "k1", "1"))
	if _, err := st.InsertSteps(context.Background(), []usage.Step{step("a", 1, usage.StepRead, at)}); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name                   string
		since                  time.Time
		steps                  bool
		usage, sessions, wantN int
	}{
		{"the floor is inclusive", at, true, 1, 1, 1},
		{"steps are read on request", at, false, 1, 1, 0},
		{"nothing before the floor", at.Add(time.Second), true, 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := st.Snapshot(context.Background(), tt.since, tt.steps)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Usage) != tt.usage || len(got.Sessions) != tt.sessions || len(got.Steps) != tt.wantN {
				t.Errorf("rows = %d/%d/%d, want %d/%d/%d", len(got.Usage), len(got.Sessions), len(got.Steps),
					tt.usage, tt.sessions, tt.wantN)
			}
		})
	}
}

func TestSnapshotRefusesAPooledStore(t *testing.T) {
	for table, pool := range map[string]string{
		"usage_record": `UPDATE usage_record SET member = 'alice'`,
		"session_step": `UPDATE session_step SET member = 'alice'`,
	} {
		t.Run(table, func(t *testing.T) {
			st := openTempStore(t)
			ctx := context.Background()
			insertLocal(t, st, repoRecord("claude-code", "s", "api", "k1", "1"))
			if _, err := st.InsertSteps(ctx, []usage.Step{step("a", 1, usage.StepRead, time.Now())}); err != nil {
				t.Fatal(err)
			}
			if _, err := st.Snapshot(ctx, time.Time{}, true); err != nil {
				t.Fatalf("a local store was refused: %v", err)
			}
			if _, err := st.db.ExecContext(ctx, pool); err != nil {
				t.Fatal(err)
			}
			if _, err := st.Snapshot(ctx, time.Time{}, true); !errors.Is(err, ErrMemberRows) {
				t.Fatalf("err = %v, want ErrMemberRows", err)
			}
		})
	}
}

// TestSnapshotReadsTheRunsAndTheRecordsAtOneMoment has a second connection finish an ingest after
// the snapshot's transaction took its view: the run it recorded must be as invisible as its rows.
func TestSnapshotReadsTheRunsAndTheRecordsAtOneMoment(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "assaio.db")
	open := func() *Store {
		st, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
		return st
	}
	reader, ingest := open(), open()
	at := time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	pass := func(key string, ranAt, stepAt time.Time) {
		insertLocal(t, ingest, repoRecord("claude-code", "s", "api", "k1", key))
		s := step(key, 1, usage.StepRead, stepAt)
		if _, err := ingest.InsertSteps(ctx, []usage.Step{s}); err != nil {
			t.Fatal(err)
		}
		if err := ingest.RecordSourceRun(ctx, []SourceRun{{Tool: "claude-code", RanAt: ranAt, Records: 1}}); err != nil {
			t.Fatal(err)
		}
	}
	pass("first", at, at)

	tx, err := reader.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	var held int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM usage_record`).Scan(&held); err != nil {
		t.Fatal(err)
	}
	pass("second", at.Add(time.Hour), at.Add(-time.Hour))

	requireMoment := func(what string, got *SnapshotRows, records int, ranAt, oldest time.Time) {
		t.Helper()
		if len(got.Usage) != records || !got.LastRuns["claude-code"].RanAt.Equal(ranAt) || !got.OldestStep.Equal(oldest) {
			t.Errorf("%s: %d records, last run %v, oldest step %v; want %d, %v, %v", what, len(got.Usage),
				got.LastRuns["claude-code"].RanAt, got.OldestStep, records, ranAt, oldest)
		}
	}
	during, err := readSnapshot(ctx, tx, time.Time{}, true)
	if err != nil {
		t.Fatal(err)
	}
	requireMoment("inside the transaction", &during, 1, at, at)
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	after, err := reader.Snapshot(ctx, time.Time{}, true)
	if err != nil {
		t.Fatal(err)
	}
	requireMoment("the next snapshot", &after, 2, at.Add(time.Hour), at.Add(-time.Hour))
}
