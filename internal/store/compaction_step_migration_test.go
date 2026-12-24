package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
)

// A store written before the two markers of one compaction were paired holds the summary's step
// directly behind the boundary's. The upgrade leaves one step for the event and touches nothing
// that is not that pair.
func TestMigration0017LeavesOneStepForACompaction(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "before.db")
	db, err := sql.Open("sqlite", storeDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	migrateThrough(t, db, "0016_covered_subagent.sql")
	if _, err := db.ExecContext(ctx, `
        INSERT INTO session_step (tool, session_id, timeline, dedupe_key, ts, ordinal, kind, member) VALUES
            ('claude-code', 's1', '',      'a1',           '2026-09-01T09:00:00Z', 1, 'assistant',  ''),
            ('claude-code', 's1', '',      'pair-first',   '2026-09-01T09:01:00Z', 2, 'compaction', ''),
            ('claude-code', 's1', '',      'pair-second',  '2026-09-01T09:01:01Z', 3, 'compaction', ''),
            ('claude-code', 's1', '',      'a2',           '2026-09-01T09:02:00Z', 4, 'assistant',  ''),
            ('claude-code', 's1', '',      'alone',        '2026-09-01T09:03:00Z', 5, 'compaction', ''),
            ('claude-code', 's1', 'agent', 'other-line',   '2026-09-01T09:01:00Z', 4, 'compaction', ''),
            ('claude-code', 's1', '',      'their-first',  '2026-09-01T09:01:00Z', 8, 'compaction', 'alice'),
            ('claude-code', 's1', '',      'their-second', '2026-09-01T09:01:01Z', 9, 'compaction', 'alice'),
            ('claude-code', 's2', '',      'next-session', '2026-09-01T09:01:00Z', 3, 'compaction', ''),
            ('codex',       's3', '',      'codex-first',  '2026-09-01T09:01:00Z', 1, 'compaction', ''),
            ('codex',       's3', '',      'codex-second', '2026-09-01T09:01:01Z', 2, 'compaction', '')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	rows, err := st.db.QueryContext(ctx, `SELECT dedupe_key FROM session_step WHERE kind = 'compaction' ORDER BY dedupe_key`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var got []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			t.Fatal(err)
		}
		got = append(got, key)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []string{"alone", "codex-first", "codex-second", "next-session", "other-line", "pair-first", "their-first"}
	if !slices.Equal(got, want) {
		t.Errorf("compaction steps after the upgrade = %v, want %v", got, want)
	}
}
