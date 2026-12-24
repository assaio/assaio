package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
)

func TestScopeSessionsNeverBlendsPopulations(t *testing.T) {
	mixed := startedAs("", 1)
	mixed[0].SessionID, mixed[0].MixedEntrypoints = "mixed", true
	silentTool := startedAs("", 4)
	for i := range silentTool {
		silentTool[i].Tool = costOnlyTool
	}
	all := func(groups ...[]store.SessionRow) (out []store.SessionRow) {
		for _, g := range groups {
			out = append(out, g...)
		}
		return out
	}
	for _, tc := range []struct {
		name     string
		sessions []store.SessionRow
		counted  int
		terminal bool
		want     SessionScope
	}{
		{
			"a terminal session counts terminal sessions only",
			all(startedAs("cli", 2), startedAs("", 3), silentTool, startedAs("exec", 1), startedAs("vscode", 2), mixed),
			2, true,
			SessionScope{Scripted: 1, Unrecognized: 2, Mixed: 1, Startless: 7},
		},
		{
			"startless sessions stand in without one",
			all(startedAs("", 3), silentTool, startedAs("sdk-py", 1), startedAs("vscode", 2), mixed),
			7, false,
			SessionScope{Scripted: 1, Unrecognized: 2, Mixed: 1},
		},
		{"scripted only", startedAs("sdk-cli", 3), 0, false, SessionScope{Scripted: 3}},
		{"unrecognized and mixed are never promoted", all(startedAs("vscode", 2), mixed), 0, false, SessionScope{Unrecognized: 2, Mixed: 1}},
		{"empty window", nil, 0, false, SessionScope{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := ScopeSessions(tc.sessions)
			got := SessionScope{Scripted: s.Scripted, Unrecognized: s.Unrecognized, Mixed: s.Mixed, Startless: s.Startless}
			if len(s.Counted) != tc.counted || !sameReasons(&got, &tc.want) {
				t.Errorf("counted %d, left out %+v; want %d and %+v", len(s.Counted), got, tc.counted, tc.want)
			}
			if s.Terminal() != tc.terminal || s.Total() != len(tc.sessions) || s.Excluded() != len(tc.sessions)-tc.counted {
				t.Errorf("terminal %v, total %d, excluded %d", s.Terminal(), s.Total(), s.Excluded())
			}
		})
	}
}

func sameReasons(a, b *SessionScope) bool {
	return a.Scripted == b.Scripted && a.Unrecognized == b.Unrecognized && a.Mixed == b.Mixed && a.Startless == b.Startless
}

// A start this build does not know stays out of the scope, so the reader has to be able to see
// what was left out: a kind of start they recognize, and the values their source wrote.
func TestUnrecognizedStartsAreNamed(t *testing.T) {
	other := append(startedAs("vscode", 3), startedAs("claude-desktop", 1)...)
	const kind = "with a start this build does not recognize, which may be an editor, a desktop app or a script"
	const named = kind + ` (recorded as "claude-desktop", "vscode")`

	beside := ScopeSessions(append(startedAs("cli", 1), other...))
	if got := beside.Caveat("this mix"); !strings.Contains(got, "4 "+named) {
		t.Errorf("Caveat = %q, want %q", got, named)
	}
	if got := beside.PublicCaveat("this mix"); !strings.Contains(got, "4 "+kind) || strings.Contains(got, "vscode") {
		t.Errorf("PublicCaveat = %q, want the kind of start and no recorded value", got)
	}
	in := BuildInput(nil, other, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
	for _, name := range []string{taxonomyName, turnEffName, contextName, rhythmName} {
		got := mustGet(t, name).Analyze(in)
		if got.Read != noDataRead || !strings.Contains(got.Takeaway, "4 "+named) {
			t.Errorf("%s: read %+v, Takeaway = %q, want it withheld and %q named", name, got.Read, got.Takeaway, named)
		}
	}
}

// A start is free text on some sources: only a value shaped like a tool's identifier is printed.
func TestOnlyAnIdentifierShapedStartIsPrinted(t *testing.T) {
	tests := []struct {
		name   string
		starts []string
		want   string
		absent string
	}{
		{"free text is counted, not printed", []string{"vscode", "Acme Corp internal tool"}, `(recorded as "vscode" and 1 other value(s))`, "Acme"},
		{"nothing printable", []string{"a path/like value", "über"}, "(recorded under 2 distinct value(s) not shown)", "path"},
		{"an over-long token", []string{strings.Repeat("x", 33)}, "(recorded under 1 distinct value(s) not shown)", "xxx"},
		{"the list is bounded", []string{"a", "b", "c", "d", "e", "f", "g"}, `"e" and 2 other value(s))`, `"f"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sessions := startedAs("cli", 1)
			for _, start := range tt.starts {
				sessions = append(sessions, startedAs(start, 1)...)
			}
			scope := ScopeSessions(sessions)
			got := scope.Caveat("this mix")
			if !strings.Contains(got, tt.want) || strings.Contains(got, tt.absent) {
				t.Errorf("Caveat = %q, want %q and no %q", got, tt.want, tt.absent)
			}
		})
	}
}
