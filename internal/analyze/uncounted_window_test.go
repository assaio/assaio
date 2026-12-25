package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
)

// TestAWindowNobodyCountedIsNotAnEmptyOne: sessions of a source with no token counter are usage, so
// no verdict may answer "No usage" or rest on zero active days there.
func TestAWindowNobodyCountedIsNotAnEmptyOne(t *testing.T) {
	rows := []store.UsageRow{
		{Day: "2026-07-11", Tool: "agy", Project: "p", ToolCalls: 2},
		{Day: "2026-07-12", Tool: "agy", Project: "p", ToolCalls: 1},
	}
	at := time.Date(2026, 7, 11, 9, 0, 0, 0, time.UTC)
	sessions := []store.SessionRow{{SessionID: "s1", Tool: "agy", Project: "p", FirstTs: at, LastTs: at.Add(time.Hour), Turns: 2, Edits: 1}}
	in := BuildInput(rows, sessions, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
	for _, v := range Validators() {
		got := v.Analyze(in)
		if got.Takeaway == "No usage in this window." {
			t.Errorf("%s: takeaway = %q over a window with usage", v.Name(), got.Takeaway)
		}
		if got.Confidence.Samples == 0 && got.Confidence.Unit == "active days" {
			t.Errorf("%s: rests on 0 active days over a window with two", v.Name())
		}
	}
	for _, name := range []string{coverageName, cacheName, concentrationName, reasoningName, subscriptionName} {
		got := mustGet(t, name).Analyze(in)
		if got.Read != noDataRead || !strings.HasPrefix(got.Takeaway, "No source in this window counts tokens") {
			t.Errorf("%s: read %q, takeaway %q", name, got.Read, got.Takeaway)
		}
		if len(got.Caveats) != 1 || !strings.Contains(got.Caveats[0], "agy") {
			t.Errorf("%s: caveats = %q, want the uncounted source named", name, got.Caveats)
		}
		if empty := mustGet(t, name).Analyze(Input{}); !strings.HasPrefix(empty.Takeaway, "No ") || strings.Contains(empty.Takeaway, "counts tokens") {
			t.Errorf("%s: an empty window reads %q", name, empty.Takeaway)
		}
	}
}
