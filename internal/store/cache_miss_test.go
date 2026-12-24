package store

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/usage"
)

func TestCacheMissesReadsOnlyTheWindow(t *testing.T) {
	ctx := context.Background()
	st := openTempStore(t)
	filter := LabelFilter{Task: "feature"}
	since := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	tests := []struct {
		name, query string
		args        []any
	}{
		{"every session", cacheMissQuery, []any{since}},
		{"annotated sessions", cacheMissFilteredQuery, append([]any{since}, filter.args()...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := st.db.QueryContext(ctx, "EXPLAIN QUERY PLAN "+tt.query, tt.args...)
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
			got := strings.Join(plan, "; ")
			if !strings.Contains(got, "SEARCH usage_record USING INDEX idx_usage_ts") {
				t.Fatalf("plan = %s, want a search on idx_usage_ts", got)
			}
		})
	}
}

func TestCacheMissesGroupsByToolAndReasonInsideTheWindow(t *testing.T) {
	ctx := context.Background()
	st := openTempStore(t)
	since := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	miss := func(tool, key, reason string, at time.Time) usage.Record {
		return usage.Record{
			Tool: tool, SessionID: "s", Timestamp: at, Model: "m", DedupeKey: key,
			Granularity: "turn", CacheMissReason: reason,
		}
	}
	if _, err := st.Insert(ctx, []usage.Record{
		miss("claude-code", "a", "ttl", since),
		miss("claude-code", "b", "ttl", since.Add(time.Hour)),
		miss("claude-code", "c", "model_change", since),
		miss("codex", "a", "ttl", since),
		miss("claude-code", "d", "", since),
		miss("claude-code", "e", "ttl", since.Add(-time.Second)),
	}); err != nil {
		t.Fatal(err)
	}
	got, err := st.CacheMisses(ctx, since)
	if err != nil {
		t.Fatal(err)
	}
	want := []CacheMissRow{
		{"claude-code", "ttl", 2},
		{"claude-code", "model_change", 1},
		{"codex", "ttl", 1},
	}
	if len(got) != len(want) {
		t.Fatalf("CacheMisses = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("CacheMisses = %+v, want %+v", got, want)
		}
	}
}
