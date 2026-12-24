package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
)

// fromTool is five editing sessions of one tool, all started the same way.
func fromTool(tool, entrypoint string) []store.SessionRow {
	out := startedAs(entrypoint, 5)
	for i := range out {
		out[i].SessionID, out[i].Tool, out[i].Edits = tool+out[i].SessionID, tool, 1
	}
	return out
}

// A figure nothing could produce says which of three things is missing: the capability in the whole
// window, a counted session at all, or the capability among the counted ones.
func TestAnAbsentSessionFigureSaysWhy(t *testing.T) {
	const (
		noSource  = "no source here records"
		noSession = "none is recorded as run from a terminal"
		notThese  = "no session counted here is from a source that records"
	)
	for _, tc := range []struct {
		name, validator string
		sessions        []store.SessionRow
		figures         []string
		want            string
	}{
		{"no source records it", contextName, fromTool(sessionTotalTool, "cli"), []string{"median turns", "peak context", "active work"}, noSource},
		{"no session is counted", contextName, fromTool(deepTool, "sdk-py"), []string{"median turns", "peak context", "active work", "compaction rate", "code sessions"}, noSession},
		{"only a left-out source records it", contextName, append(fromTool(sessionTotalTool, "cli"), fromTool(deepTool, "sdk-py")...), []string{"median turns", "peak context", "active work"}, notThese},
		{"no source records a length", rhythmName, fromTool(sessionTotalTool, "cli"), []string{"focused time per session", "marathons"}, noSource},
		{"only a left-out source records a length", rhythmName, append(fromTool(sessionTotalTool, "cli"), fromTool(deepTool, "exec")...), []string{"focused time per session", "marathons"}, notThese},
		{"no source counts tokens", turnEffName, fromTool("agy", "cli"), []string{"output/turn"}, noSource},
		{"only a left-out source counts tokens", turnEffName, append(fromTool("agy", "cli"), fromTool(deepTool, "exec")...), []string{"output/turn"}, "no counted session with edits comes from a source that records both"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := BuildInput(nil, tc.sessions, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
			got := mustGet(t, tc.validator).Analyze(in)
			for _, label := range tc.figures {
				if f := findFigure(t, got.Figures, label); f.Value != "—" || !strings.HasPrefix(f.Note, tc.want) {
					t.Errorf("%s = %q (%s), want — because %q", label, f.Value, f.Note, tc.want)
				}
			}
		})
	}
}

// A session recorded under two starts may have run from a terminal under one of them, so a window
// holding one denies only a session run from a terminal alone.
func TestAMixedSessionIsNotDeniedItsTerminal(t *testing.T) {
	mixed := startedAs("", 1)
	mixed[0].MixedEntrypoints = true
	for _, tc := range []struct {
		name     string
		sessions []store.SessionRow
		alone    bool
	}{
		{"mixed beside scripted", append(startedAs("exec", 5), mixed...), true},
		{"mixed beside startless", append(startedAs("", 5), mixed...), true},
		{"scripted only", startedAs("exec", 5), false},
		{"startless only", startedAs("", 5), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := BuildInput(nil, tc.sessions, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
			for _, name := range []string{taxonomyName, turnEffName, contextName, rhythmName, adoptionName} {
				got := mustGet(t, name).Analyze(in)
				text := got.Takeaway + "\n" + figureNotes(got.Figures) + "\n" + strings.Join(got.Caveats, "\n")
				const denied = "recorded as run from a terminal"
				said, alone := strings.Count(text, denied), strings.Count(text, denied+" alone")
				if said == 0 || tc.alone && alone != said || !tc.alone && alone != 0 {
					t.Errorf("%s: %d mentions of a terminal start, %d of them \"alone\":\n%s", name, said, alone, text)
				}
			}
		})
	}
}
