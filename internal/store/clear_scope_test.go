package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/usage"
)

// seedClearable builds a store holding two tools' records on two days, one ingest
// watermark per tool, and one label per session -- everything the scope flags can select.
func seedClearable(t *testing.T, base time.Time) *Store {
	t.Helper()
	ctx := context.Background()
	s := newStore(t)
	if _, err := s.Insert(ctx, []usage.Record{
		{Tool: "claude-code", SessionID: "s1", Timestamp: base, Model: "m", InputTokens: 1, DedupeKey: "old-claude"},
		{Tool: "claude-code", SessionID: "s1", Timestamp: base.Add(48 * time.Hour), Model: "m", InputTokens: 1, DedupeKey: "new-claude"},
		{Tool: "codex", SessionID: "s2", Timestamp: base, Model: "m", InputTokens: 1, DedupeKey: "old-codex"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordIngest(ctx, "v1", base, []IngestEntry{
		{Path: "/logs/a.jsonl", Tool: "claude-code", Size: 1, MtimeNS: 1},
		{Path: "/logs/b.jsonl", Tool: "codex", Size: 1, MtimeNS: 1},
	}); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []SessionRef{{SessionID: "s1"}, {SessionID: "s2"}} {
		if err := s.Mark(ctx, ref, SessionLabel{Task: "feature", MarkedAt: base}); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func ingestPaths(t *testing.T, s *Store) []string {
	t.Helper()
	state, err := s.IngestState(context.Background(), "v1")
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(state))
	for p := range state {
		out = append(out, p)
	}
	return out
}

// TestClearAllForgetsWhatItRead is B121: emptying usage_record without clearing the
// per-input watermarks leaves every input matching on size/mtime/version, so the next
// backfill reports "unchanged" and imports nothing.
func TestClearAllForgetsWhatItRead(t *testing.T) {
	base := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	s := seedClearable(t, base)
	if _, err := s.Clear(context.Background(), time.Time{}, ""); err != nil {
		t.Fatal(err)
	}
	if got := ingestPaths(t, s); len(got) != 0 {
		t.Fatalf("ingest watermarks after clear --all = %v, want none (a plain backfill must re-read)", got)
	}
}

// TestClearAllLeavesOnlyWhatIsNotHistory walks the schema rather than a list, so a table added later
// is erased or excused here.
func TestClearAllLeavesOnlyWhatIsNotHistory(t *testing.T) {
	ctx := context.Background()
	base := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	kept := map[string]string{
		"schema_migration": "which migrations ran",
		"sync_protocol":    "which protocol this store speaks",
		"repository_salt":  "redrawn, never empty",
		"session_label":    "typed by a person; only --labels deletes it",
	}
	s := archivedStore(t)
	insertLocal(t, s, repoRecord("claude-code", "s1", "api", "v1:a", "1"))
	if err := s.RecordSourceRun(ctx, []SourceRun{{Tool: "claude-code", RanAt: base, Discovered: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveDigestSnapshot(ctx, &DigestSnapshot{TakenAt: base, Window: "7d", Payload: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CoverAgents(ctx, "claude-code", map[string]time.Time{"a": base}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.InsertSteps(ctx, []usage.Step{{
		Tool: "claude-code", SessionID: "s1", DedupeKey: "k", Timestamp: base, Ordinal: 1, Kind: usage.StepRead,
	}}); err != nil {
		t.Fatal(err)
	}
	before := tableRows(t, s)
	for table, n := range before {
		if n == 0 {
			t.Fatalf("%s is empty before the clear, so this test cannot see it emptied", table)
		}
	}
	if _, err := s.Clear(ctx, time.Time{}, ""); err != nil {
		t.Fatal(err)
	}
	for table, n := range tableRows(t, s) {
		if _, excused := kept[table]; !excused && n != 0 {
			t.Errorf("%s holds %d row(s) after clear --all, want none", table, n)
		}
	}
	if history, err := s.SourceHistory(ctx); err != nil || len(history) != 0 {
		t.Errorf("source history = %v (err %v), want a new store's empty one", history, err)
	}
}

func tableRows(t *testing.T, s *Store) map[string]int {
	t.Helper()
	ctx := context.Background()
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		counts[name] = 0
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		t.Fatal(err)
	}
	for name := range counts {
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM "`+name+`"`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		counts[name] = n
	}
	return counts
}

func TestScopedClearsKeepTheSourceHistory(t *testing.T) {
	base := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	for name, scope := range map[string]ClearScope{"one tool": {Tool: "codex"}, "older than": {Before: base}} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			s := seedClearable(t, base)
			if err := s.RecordSourceRun(ctx, []SourceRun{{Tool: "codex", RanAt: base, Discovered: 1}}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.ClearScoped(ctx, scope); err != nil {
				t.Fatal(err)
			}
			if history, err := s.SourceHistory(ctx); err != nil || len(history["codex"]) != 1 {
				t.Errorf("source history = %v (err %v), want it kept", history, err)
			}
		})
	}
}

func TestClearToolForgetsOnlyThatToolsInputs(t *testing.T) {
	base := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	s := seedClearable(t, base)
	if _, err := s.Clear(context.Background(), time.Time{}, "codex"); err != nil {
		t.Fatal(err)
	}
	got := ingestPaths(t, s)
	if len(got) != 1 || got[0] != "/logs/a.jsonl" {
		t.Fatalf("ingest watermarks after clear --tool codex = %v, want only claude-code's", got)
	}
}

// TestClearOlderThanKeepsWatermarks pins the deliberate other half: pruning history is a
// request to forget records, not to re-import them on the next run.
func TestClearOlderThanKeepsWatermarks(t *testing.T) {
	base := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	s := seedClearable(t, base)
	if _, err := s.Clear(context.Background(), base.Add(24*time.Hour), ""); err != nil {
		t.Fatal(err)
	}
	if got := ingestPaths(t, s); len(got) != 2 {
		t.Fatalf("ingest watermarks after a time-scoped clear = %v, want both kept", got)
	}
}

// TestClearScopedLabels pins which annotations a clear takes: only those of sessions it removes
// entirely, since no re-import rebuilds one. s1 is claude-code's and spans the cutoff, s2 is
// codex's and precedes it, and orphan has no usage row to tie it to any scope.
func TestClearScopedLabels(t *testing.T) {
	base := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	cutoff := base.Add(24 * time.Hour)
	for _, tc := range []struct {
		name  string
		scope ClearScope
		kept  []string
	}{
		{"one tool", ClearScope{Tool: "codex", Labels: true}, []string{"orphan", "s1"}},
		{"older than", ClearScope{Before: cutoff, Labels: true}, []string{"orphan", "s1"}},
		{"one tool, older than", ClearScope{Before: cutoff, Tool: "claude-code", Labels: true}, []string{"orphan", "s1", "s2"}},
		{"older than everything stored", ClearScope{Before: base.AddDate(1, 0, 0), Labels: true}, []string{"orphan"}},
		{"everything", ClearScope{Labels: true}, nil},
		{"labels not asked for", ClearScope{}, []string{"orphan", "s1", "s2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s := seedClearable(t, base)
			if err := s.Mark(ctx, SessionRef{SessionID: "orphan"}, SessionLabel{Task: "chore", MarkedAt: base}); err != nil {
				t.Fatal(err)
			}
			done, err := s.ClearScoped(ctx, tc.scope)
			if err != nil {
				t.Fatal(err)
			}
			var kept []string
			for _, id := range []string{"orphan", "s1", "s2"} {
				if _, ok, err := s.Label(ctx, SessionRef{SessionID: id}); err != nil {
					t.Fatal(err)
				} else if ok {
					kept = append(kept, id)
				}
			}
			if !slices.Equal(kept, tc.kept) {
				t.Errorf("labels kept = %v, want %v", kept, tc.kept)
			}
			if want := int64(3 - len(tc.kept)); done.Labels != want {
				t.Errorf("Cleared.Labels = %d, want %d", done.Labels, want)
			}
		})
	}
}

// A label belongs to one member's session, so another member's surviving rows under the same
// session id must not keep it, nor their removal take it.
func TestClearScopedLabelsMatchTheMember(t *testing.T) {
	ctx := context.Background()
	base := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	s := newStore(t)
	if _, err := s.InsertSynced(ctx, []usage.Record{
		{Tool: "codex", SessionID: "s", Member: "a", Timestamp: base, Model: "m", InputTokens: 1, DedupeKey: "a:1"},
		{Tool: "claude-code", SessionID: "s", Member: "b", Timestamp: base, Model: "m", InputTokens: 1, DedupeKey: "b:1"},
	}); err != nil {
		t.Fatal(err)
	}
	for _, member := range []string{"a", "b"} {
		if err := s.Mark(ctx, SessionRef{SessionID: "s", Member: member}, SessionLabel{Task: "feature", MarkedAt: base}); err != nil {
			t.Fatal(err)
		}
	}
	if done, err := s.ClearScoped(ctx, ClearScope{Tool: "codex", Labels: true}); err != nil || done.Labels != 1 {
		t.Fatalf("ClearScoped = %+v (err %v), want one label", done, err)
	}
	if _, ok, err := s.Label(ctx, SessionRef{SessionID: "s", Member: "b"}); err != nil || !ok {
		t.Fatalf("member b's label kept = %v (err %v), want it kept", ok, err)
	}
}

// No index covers session_id, so a subquery correlated on it scans usage_record once per label.
func TestScopedLabelDeleteScansUsageOnce(t *testing.T) {
	s := newStore(t)
	rows, err := s.db.QueryContext(context.Background(), `EXPLAIN QUERY PLAN `+scopedLabelDelete, "", "", "codex", "codex")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(plan, "\n")
	if !strings.Contains(got, "usage_record") || strings.Contains(got, "CORRELATED") {
		t.Fatalf("plan is not one uncorrelated read of usage_record:\n%s", got)
	}
}

func TestDeleteLabelsUnscopedDeletesEverything(t *testing.T) {
	ctx := context.Background()
	base := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	s := seedClearable(t, base)
	// A label whose session has no usage rows at all: only the unscoped delete may take it,
	// because no scope can prove it belongs to the tool or window being cleared.
	if err := s.Mark(ctx, SessionRef{SessionID: "orphan"}, SessionLabel{Task: "chore", MarkedAt: base}); err != nil {
		t.Fatal(err)
	}
	n, err := s.DeleteLabels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("DeleteLabels(unscoped) = %d, want 3", n)
	}
}
