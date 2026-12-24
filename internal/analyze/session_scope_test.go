package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/store"
)

// startedAs is n one-turn sessions of a tool that records everything, all started the same way.
func startedAs(entrypoint string, n int) []store.SessionRow {
	out := sessionsFrom(deepTool, n)
	for i := range out {
		out[i].SessionID, out[i].Entrypoint, out[i].Turns = entrypoint+out[i].SessionID, entrypoint, 1
	}
	return out
}

// mixedPopulation is 5 terminal sessions -- 4 editing in ten turns, 2 compacted -- beside 15 that
// are not a person's: 12 one-shot SDK edits, 2 with no recorded start, 1 started two ways.
func mixedPopulation() []store.SessionRow {
	terminal := startedAs("cli", 5)
	for i := range terminal {
		terminal[i].Turns, terminal[i].OutputTokens = 10, 1000
		terminal[i].FirstTs = time.Date(2026, 7, 10+i%2, 9, 0, 0, 0, time.UTC)
		terminal[i].LastTs = terminal[i].FirstTs.Add(time.Hour)
		if i > 0 {
			terminal[i].Edits = 3
		}
		if i < 2 {
			terminal[i].Compactions = 1
		}
	}
	scripted := startedAs("sdk-cli", 12)
	for i := range scripted {
		scripted[i].Edits = 20
	}
	conflicting := startedAs("", 1)
	conflicting[0].SessionID, conflicting[0].MixedEntrypoints = "conflict", true
	return append(append(append(terminal, scripted...), startedAs("", 2)...), conflicting...)
}

func TestSessionSharesReadOnlyTerminalSessions(t *testing.T) {
	usage := []store.UsageRow{
		{Day: "2026-07-10", Tool: deepTool, Project: "p", Entrypoint: "cli", In: 10},
		{Day: "2026-07-11", Tool: deepTool, Project: "p", Entrypoint: "cli", In: 10},
		{Day: "2026-07-12", Tool: deepTool, Project: "p", Entrypoint: "sdk-cli", In: 10},
	}
	in := BuildInput(usage, mixedPopulation(), testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
	for _, tc := range []struct{ validator, figure, want string }{
		{taxonomyName, "conversational", "20%"},      // 1 of 5, not 4 of 20
		{taxonomyName, "heavy-edit", "0%"},           // the 12 scripted sessions are the only heavy ones
		{turnEffName, "one-shot rate", "0%"},         // 0 of 4, not 12 of 16
		{turnEffName, "median turns", "10"},          // the scripted median is 1
		{contextName, "compaction rate", "40%"},      // 2 of 5, not 2 of 20
		{contextName, "sessions", "5"},               // the row's own population
		{contextName, "code sessions", "80%"},        // 4 of 5, not 16 of 20
		{adoptionName, "sessions/active-day", "2.5"}, // 5 over the 2 terminal days, not 20 over 3
	} {
		t.Run(tc.validator+"/"+tc.figure, func(t *testing.T) {
			got := mustGet(t, tc.validator).Analyze(in)
			if f := findFigure(t, got.Figures, tc.figure); f.Value != tc.want {
				t.Errorf("%s = %q, want %q", tc.figure, f.Value, tc.want)
			}
			caveats := strings.Join(got.Caveats, "\n")
			for _, want := range []string{
				"5 of 20 in this window", "That leaves out 15 (75%)",
				"12 started by a script or an SDK caller",
				"2 with no start this build could read",
				"1 recorded under more than one start",
			} {
				if !strings.Contains(caveats, want) {
					t.Errorf("Caveats = %q, want the excluded population stated: %q", caveats, want)
				}
			}
		})
	}
}

// A window holding only scripted runs, or starts this build does not recognize from a source that
// does record them, holds no share to read, and not a zero either.
func TestSessionSharesWithholdWithoutATerminalSession(t *testing.T) {
	for _, entrypoint := range []string{"sdk-py", "exec", "vscode"} {
		sessions := startedAs(entrypoint, 6)
		for i := range sessions {
			sessions[i].Edits = 2
		}
		in := BuildInput(nil, sessions, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
		for _, name := range []string{taxonomyName, turnEffName, contextName, rhythmName} {
			got := Evaluate(mustGet(t, name), &in)
			if got.Read != noDataRead || got.Confidence.Label != ConfidenceInsufficient {
				t.Errorf("%s over %q sessions: read %+v at %s confidence, want it withheld", name, entrypoint, got.Read, got.Confidence.Label)
			}
			if !strings.Contains(got.Takeaway, "run from a terminal") {
				t.Errorf("%s over %q sessions: Takeaway = %q, want the scope named as the reason", name, entrypoint, got.Takeaway)
			}
			for _, f := range got.Figures {
				if f.Value != "—" {
					t.Errorf("%s over %q sessions: %s = %q, want —", name, entrypoint, f.Label, f.Value)
				}
			}
		}
		adoption := mustGet(t, adoptionName).Analyze(in)
		if f := findFigure(t, adoption.Figures, "sessions/active-day"); f.Value != "—" {
			t.Errorf("adoption over %q sessions: sessions/active-day = %q, want —", entrypoint, f.Value)
		}
	}
}

// A window with no terminal session is read over the sessions without a recorded start, and says
// so; one terminal session is enough to leave those out.
func TestStartlessSessionsAreCountedOnlyWithoutATerminalSession(t *testing.T) {
	edited := func(entrypoint string, n int) []store.SessionRow {
		out := startedAs(entrypoint, n)
		for i := range out {
			out[i].Edits = 2
		}
		return out
	}
	read := func(sessions []store.SessionRow, name string) (Result, string) {
		in := BuildInput(nil, sessions, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
		got := Evaluate(mustGet(t, name), &in)
		return got, got.Takeaway + "\n" + figureNotes(got.Figures) + "\n" + strings.Join(got.Caveats, "\n")
	}
	for _, name := range []string{taxonomyName, turnEffName, contextName, rhythmName} {
		t.Run(name, func(t *testing.T) {
			got, text := read(append(edited("", 6), edited("exec", 2)...), name)
			if got.Read == noDataRead {
				t.Errorf("sessions without a recorded start were withheld: %q", got.Takeaway)
			}
			for _, want := range []string{
				"sessions with no start this build could read -- 6 of 8 in this window", "That leaves out 2 (25%)",
				"No session in this window is recorded as run from a terminal", "a scripted run among the ones counted cannot be told apart",
			} {
				if !strings.Contains(text, want) {
					t.Errorf("result says %q, want %q", text, want)
				}
			}
			if notes := figureNotes(got.Figures); strings.Contains(notes, "run from a terminal") {
				t.Errorf("a figure's note calls the counted sessions run from a terminal: %q", notes)
			}
			for _, banned := range []string{"terminal sessions", "a person"} {
				if strings.Contains(text, banned) {
					t.Errorf("result calls sessions without a recorded start %q: %q", banned, text)
				}
			}

			_, text = read(append(edited("", 6), edited("cli", 6)...), name)
			for _, want := range []string{"6 of 12 in this window", "6 with no start this build could read", "terminal sessions"} {
				if !strings.Contains(text, want) {
					t.Errorf("with a terminal session: result says %q, want %q", text, want)
				}
			}
		})
	}
}

func figureNotes(figures []Figure) string {
	var out []string
	for _, f := range figures {
		out = append(out, f.Label+" "+f.Value+" "+f.Note)
	}
	return strings.Join(out, "\n")
}

func TestSessionScopeCaveatNamesOnlyTheReasonsPresent(t *testing.T) {
	for _, tc := range []struct {
		name     string
		sessions []store.SessionRow
		want     string
	}{
		{"nothing left out", startedAs("cli", 3), "all 3 in this window."},
		{
			"one reason", append(startedAs("cli", 1), startedAs("exec", 3)...),
			"1 of 4 in this window. That leaves out 3 (75%) -- 3 started by a script or an SDK caller.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope := ScopeSessions(tc.sessions)
			if got := scope.Caveat("this mix"); !strings.HasSuffix(got, tc.want) {
				t.Errorf("caveat = %q, want it to end %q", got, tc.want)
			}
		})
	}
}

func TestSessionScopeSeparatesASilentSourceFromAnotherPopulation(t *testing.T) {
	silent, other := sessionsFrom(costOnlyTool, 2), startedAs("exec", 2)
	for _, tc := range []struct {
		name     string
		sessions []store.SessionRow
		want     string
	}{
		{"no source records it", silent, "No source in this window records file edits"},
		{"only sessions outside the scope record it", append(silent, other...), "No session recorded as run from a terminal comes from a source that records file edits"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope := ScopeSessions(tc.sessions)
			got := scope.nothingAnswers(tc.sessions, "records file edits", "it cannot be read", parser.SignalEditsCount)
			if !strings.HasPrefix(got, tc.want) {
				t.Errorf("got %q, want prefix %q", got, tc.want)
			}
		})
	}
}
