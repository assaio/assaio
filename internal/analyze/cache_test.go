package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
)

// TestCacheHygieneReportsReuseShare covers the healthy path: when most billed input is
// served from cache, the read share is reported and the takeaway says so.
func TestCacheHygieneReportsReuseShare(t *testing.T) {
	usage := []store.UsageRow{
		{Day: "2026-07-10", Tool: "claude-code", Model: "claude-sonnet-4-5", Project: "web", In: 200, Out: 100, CacheRead: 800, CacheWrite: 100},
	}
	in := BuildInput(usage, nil, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
	got := mustGet(t, cacheName).Analyze(in)

	// reuse = CacheRead/(CacheRead+Input) = 800/1000 = 80%.
	if !strings.Contains(figureValues(got.Figures), "80%") {
		t.Fatalf("Figures = %q, want an 80%% cache-read share", figureValues(got.Figures))
	}
	if !strings.Contains(got.Takeaway, "served from cache") {
		t.Fatalf("Takeaway = %q, want the healthy-reuse message", got.Takeaway)
	}
}

// TestCacheHygieneFlagsWriteWaste covers the honest waste signal: cache written far more
// than it is read back is called out rather than passed off as efficient.
func TestCacheHygieneFlagsWriteWaste(t *testing.T) {
	usage := []store.UsageRow{
		{Day: "2026-07-10", Tool: "claude-code", Model: "claude-sonnet-4-5", Project: "web", In: 900, Out: 100, CacheRead: 100, CacheWrite: 900},
	}
	in := BuildInput(usage, nil, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
	got := mustGet(t, cacheName).Analyze(in)

	// reuse = 100/1000 = 10% -> not healthy, and writes far outweigh reads.
	if !strings.Contains(got.Takeaway, "written more than it is reused") {
		t.Fatalf("Takeaway = %q, want the cache-write-waste message", got.Takeaway)
	}
}

// TestCacheWritesCountOnlySourcesThatRecordThem: a source with reads and no write counter hid a
// write nobody read back, by putting its own reads on the other side of the comparison.
func TestCacheWritesCountOnlySourcesThatRecordThem(t *testing.T) {
	row := func(tool string, read, write int64) store.UsageRow {
		return store.UsageRow{Day: "2026-07-10", Tool: tool, Model: "claude-sonnet-4-5", In: 900, CacheRead: read, CacheWrite: write}
	}
	for _, tc := range []struct {
		name        string
		rows        []store.UsageRow
		value, note string
		flagged     bool
		caveat      string
	}{
		{"every source records writes", []store.UsageRow{row("claude-code", 100, 900)}, "900", "written more than reused", true, ""},
		{"a silent source's reads join neither side", []store.UsageRow{row("claude-code", 100, 900), row("codex", 50_000, 0)}, "900", "written more than reused", true, "the comparison with reads exclude codex"},
		{"no source records writes", []store.UsageRow{row("codex", 50_000, 0), row("gemini-cli", 10, 0)}, "—", "no source here records them", false, "(codex, gemini-cli) records cache writes"},
		{"a source that records writes and wrote none", []store.UsageRow{row("claude-code", 100, 0)}, "0", "", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := BuildInput(tc.rows, nil, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
			got := mustGet(t, cacheName).Analyze(in)
			if f := findFigure(t, got.Figures, "cache writes"); f.Value != tc.value || f.Note != tc.note {
				t.Errorf("cache writes = %+v, want %q (%q)", f, tc.value, tc.note)
			}
			if flagged := strings.Contains(got.Takeaway, "written more than it is reused"); flagged != tc.flagged {
				t.Errorf("Takeaway = %q, write waste named = %v, want %v", got.Takeaway, flagged, tc.flagged)
			}
			if caveats := strings.Join(got.Caveats, "\n"); !strings.Contains(caveats, tc.caveat) {
				t.Errorf("Caveats = %q, want %q", caveats, tc.caveat)
			}
		})
	}
}
