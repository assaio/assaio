package snapshot_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/assaio/assaio/internal/usage"
)

func TestAnUnansweredCounterIsNull(t *testing.T) {
	counters := []string{
		"tokens.input", "tokens.output", "tokens.cacheRead", "tokens.cacheWrite", "tokens.cacheWrite1h", "tokens.reasoning",
		"activity.linesAdded", "activity.linesRemoved", "activity.edits", "activity.toolCalls",
		"activity.toolReads", "activity.toolErrors", "activity.rejected", "activity.compactions", "activity.reworkLines",
		"sidechain", "cost.usd", "model",
	}
	tests := []struct {
		session  string
		wantNull string
	}{
		{"s-first", "tokens.reasoning"},
		{"s-third", "tokens.reasoning cost.usd"},
		{"s-codex", "tokens.cacheWrite tokens.cacheWrite1h activity.toolErrors activity.rejected sidechain"},
		{"s-agy", `tokens.input tokens.output tokens.cacheRead tokens.cacheWrite tokens.cacheWrite1h
			tokens.reasoning activity.linesAdded activity.linesRemoved activity.toolErrors
			activity.rejected activity.compactions activity.reworkLines sidechain cost.usd model`},
		{"s-plugin", `tokens.cacheWrite1h activity.linesAdded activity.linesRemoved activity.edits
			activity.toolCalls activity.toolReads activity.toolErrors activity.rejected
			activity.compactions activity.reworkLines sidechain`},
	}
	lines := rawLines(t, export(t, fixtureStore(t), false))
	for _, tt := range tests {
		t.Run(tt.session, func(t *testing.T) {
			line := find(t, lines, "usage", tt.session)
			for _, path := range counters {
				want := slices.Contains(strings.Fields(tt.wantNull), path)
				if got := lookup(line, path) == nil; got != want {
					t.Errorf("%s null = %v, want %v (value %v)", path, got, want, lookup(line, path))
				}
			}
		})
	}
}

func TestASessionFigureIsNullWhereItsSourceIsSilent(t *testing.T) {
	st := fixtureStore(t)
	reread(t, st, usage.Record{
		Tool: "copilot-cli", SessionID: "s-copilot", DedupeKey: "raw-copilot-1", Model: "gpt-5",
		Timestamp: at, Granularity: "session", InputTokens: 5, OutputTokens: 6,
	})
	tests := []struct{ session, wantNull, wantStatus string }{
		{"s-first", "", "resolved"},
		{"s-shared", "turns activeMinutes peakContextTokens", "ambiguous"},
		{"s-codex", "", "unresolved"},
		{"s-agy", "outputTokens peakContextTokens compactions", "unresolved"},
		{"s-copilot", "turns activeMinutes peakContextTokens edits compactions", "unresolved"},
	}
	lines := rawLines(t, export(t, st, false))
	for _, tt := range tests {
		t.Run(tt.session, func(t *testing.T) {
			line := find(t, lines, "session", tt.session)
			for _, path := range []string{"turns", "activeMinutes", "outputTokens", "peakContextTokens", "edits", "compactions"} {
				want := slices.Contains(strings.Fields(tt.wantNull), path)
				if got := line[path] == nil; got != want {
					t.Errorf("%s null = %v, want %v", path, got, want)
				}
			}
			if got := lookup(line, "repository.status"); got != tt.wantStatus {
				t.Errorf("repository.status = %v, want %s", got, tt.wantStatus)
			}
		})
	}
}

// TestCallsWithNoPurposeAreNotAnErrorFreeRow: a row read before the purpose split was recorded
// holds calls and zeros, and those zeros are not measurements.
func TestCallsWithNoPurposeAreNotAnErrorFreeRow(t *testing.T) {
	st := fixtureStore(t)
	bare := claudeTurn("s-bare", "raw-bare-1", keyFirst, 9)
	bare.ToolReads, bare.ToolWrites = 0, 0
	reread(t, st, bare)
	line := find(t, rawLines(t, export(t, st, false)), "usage", "s-bare")
	for path, wantNull := range map[string]bool{
		"activity.toolCalls": false, "activity.toolReads": true, "activity.toolOther": true, "activity.toolErrors": true,
	} {
		if got := lookup(line, path) == nil; got != wantNull {
			t.Errorf("%s null = %v, want %v", path, got, wantNull)
		}
	}
}

func find(t *testing.T, lines []map[string]any, kind, session string) map[string]any {
	t.Helper()
	for _, l := range lines {
		if l["type"] == kind && l["session"] == session {
			return l
		}
	}
	t.Fatalf("no %s line for session %s", kind, session)
	return nil
}

func lookup(line map[string]any, path string) any {
	var v any = line
	for key := range strings.SplitSeq(path, ".") {
		v = v.(map[string]any)[key]
	}
	return v
}
