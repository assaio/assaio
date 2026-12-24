package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
)

// TestSessionTaxonomyBucketsByEdits checks the conversational/light/heavy split and that a
// conversational-majority window reads as chat-led (design/debug work), not waste.
func TestSessionTaxonomyBucketsByEdits(t *testing.T) {
	sessions := []store.SessionRow{
		{Tool: "claude-code", Entrypoint: "cli", SessionID: "a", Edits: 0, Turns: 3},
		{Tool: "claude-code", Entrypoint: "cli", SessionID: "b", Edits: 0, Turns: 2},
		{Tool: "claude-code", Entrypoint: "cli", SessionID: "c", Edits: 0, Turns: 1},
		{Tool: "claude-code", Entrypoint: "cli", SessionID: "d", Edits: 3, Turns: 5},
		{Tool: "claude-code", Entrypoint: "cli", SessionID: "e", Edits: 25, Turns: 12},
	}
	in := BuildInput(nil, sessions, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
	got := mustGet(t, taxonomyName).Analyze(in)

	if !strings.Contains(figureValues(got.Figures), "60%") { // 3 of 5 conversational
		t.Fatalf("Figures = %q, want 60%% conversational", figureValues(got.Figures))
	}
	if !strings.Contains(got.Takeaway, "conversational") {
		t.Fatalf("Takeaway = %q, want the chat-led message", got.Takeaway)
	}
}

// The coverage note credits the sources behind the mix, not every source able to be, and names
// the population the scope counted.
func TestSessionTaxonomyCoverageNamesTheWindowsSources(t *testing.T) {
	for _, tc := range []struct{ entrypoint, want string }{
		{"cli", "75% of all sessions in the window are sessions recorded as run from a terminal from a source that records file edits (" + deepTool + "). The rest are excluded"},
		{"", "75% of all sessions in the window are sessions with no start this build could read from a source that records file edits (" + deepTool + "). The rest are excluded"},
	} {
		silent := startedAs(tc.entrypoint, 2)
		for i := range silent {
			silent[i].Tool = costOnlyTool
		}
		in := BuildInput(nil, append(startedAs(tc.entrypoint, 6), silent...), testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
		got := strings.Join(mustGet(t, taxonomyName).Analyze(in).Caveats, "\n")
		if !strings.Contains(got, tc.want) {
			t.Errorf("start %q: Caveats = %q, want %q", tc.entrypoint, got, tc.want)
		}
	}
}
