package share

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/analyze"
	"github.com/assaio/assaio/internal/store"
)

func startedBy(tool, entrypoint string, n int, start time.Time) []store.SessionRow {
	out := make([]store.SessionRow, 0, n)
	for range n {
		out = append(out, store.SessionRow{
			SessionID: tool + entrypoint, Tool: tool, Entrypoint: entrypoint, Turns: 5, ActiveMinutes: 30, Compactions: 1,
			FirstTs: start, LastTs: start.Add(time.Hour),
		})
	}
	return out
}

// windowOf is a window of the days given ending on a Sunday, every session of it on that Sunday.
func windowOf(days int, sessions []store.SessionRow) analyze.Input {
	now := time.Date(2026, 8, 16, 20, 0, 0, 0, time.Local)
	usage := []store.UsageRow{{Day: "2026-08-16", Tool: "claude-code", Model: "m", In: 10}}
	in := analyze.BuildInput(usage, sessions, nil, now, 7*24*time.Hour, analyze.Delegation{})
	in.WindowStart = now.AddDate(0, 0, -days)
	return in
}

// TestTheCardWithholdsAThinSessionShare: a share the report refuses to read, or one over fewer
// sessions than its sentence names, is not printed on the card, in the post or by an archetype.
func TestTheCardWithholdsAThinSessionShare(t *testing.T) {
	sunday := time.Date(2026, 8, 16, 10, 0, 0, 0, time.Local)
	scripted := startedBy("claude-code", "sdk-py", 1000, sunday)
	for _, tc := range []struct {
		name     string
		sessions []store.SessionRow
		want     bool
	}{
		{"one terminal session beside scripted ones", append(startedBy("claude-code", "cli", 1, sunday), scripted...), false},
		{"some counted sessions record no edits", append(startedBy("claude-code", "cli", 6, sunday), startedBy("cline", "cli", 3, sunday)...), false},
		{"enough sessions, all recording edits", append(startedBy("claude-code", "cli", 6, sunday), scripted...), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := windowOf(30, tc.sessions)
			a := Build(in, evaluated(&in), "last 30 days", Basis{ReadThrough: in.Now})
			lines := []string{a.Hook.Line, a.Hook.Sub, a.Archetype.Flavor, a.Profile.Line, a.Post}
			for _, ax := range a.Profile.Axes {
				lines = append(lines, ax.Value)
			}
			text := strings.Join(lines, "\n")
			if got := strings.Contains(text, "no file edit") || strings.Contains(text, "without an edit"); got != tc.want {
				t.Errorf("edit share printed = %v, want %v:\n%s", got, tc.want, text)
			}
		})
	}
}

// TestSessionTimingNeedsAWholeWeek: in a window of two days the calendar decides the weekend share,
// and a store that began yesterday has no more than that behind any window.
func TestSessionTimingNeedsAWholeWeek(t *testing.T) {
	sessions := startedBy("claude-code", "cli", 8, time.Date(2026, 8, 16, 10, 0, 0, 0, time.Local))
	for _, tc := range []struct {
		name         string
		days, stored int
		want         bool
	}{
		{"two days", 2, 60, false},
		{"six days", 6, 60, false},
		{"seven days", 7, 60, true},
		{"a long window over a young store", 30, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := windowOf(tc.days, sessions)
			in.HistoryStart = in.Now.AddDate(0, 0, -tc.stored)
			f := gather(&in, index(evaluated(&in)))
			if f.weekend.ok != tc.want || f.offHours.ok != tc.want {
				t.Fatalf("weekend %+v, off-hours %+v, want published = %v", f.weekend, f.offHours, tc.want)
			}
			f.conversational, f.compaction = num{}, num{} // outranked, so only the timing can decide
			if got := classify(&f).Name; (got == "The Off-Hours Shift") != tc.want {
				t.Errorf("archetype = %q, want the timing one = %v", got, tc.want)
			}
			if got := strings.Contains(pick(&f, false).Line, "started"); got != tc.want {
				t.Errorf("hook = %q, want a session-timing line = %v", pick(&f, false).Line, tc.want)
			}
		})
	}
}

// TestALineOfTotalsCarriesNoSessionCount: tokens, lines and cost are not narrowed by how a session
// started, so a count of some of the sessions on the same line would be read as the sessions behind
// those totals.
func TestALineOfTotalsCarriesNoSessionCount(t *testing.T) {
	scope := analyze.ScopeSessions(append(startedBy("claude-code", "cli", 40, time.Now()), startedBy("claude-code", "exec", 60, time.Now())...))
	f := facts{sessions: 40, scope: scope, tokens: 1_200_000_000, tokensOK: true, lines: 90_000, linesOK: true, perHundred: "$4.19", historyDay: 2}
	young := f
	young.tokens, young.lines = 2_000_000, 10
	day := pick(&young, false)
	for name, line := range map[string]string{
		"scale": scaleSub(&f), "output": outputSub(&f), "money": moneySub(&f), "day one": day.Line, "every session": everySessionSub(&f),
	} {
		if line == "" || strings.Contains(line, "40") {
			t.Errorf("%s = %q, want totals and no count of 40 sessions", name, line)
		}
	}
	if want := "Across all launch methods: 1.2B tokens · 90,000 lines"; everySessionSub(&f) != want {
		t.Errorf("under a session line: %q, want %q", everySessionSub(&f), want)
	}
	if !strings.HasPrefix(day.Line, "Less than a week of history in assaio") || day.sessions {
		t.Errorf("hook = %+v, want the short-history line marked as stating no session figure", day)
	}
}

// TestTheFocusedPercentileIsNotCalledTheLongest: it is a 95th percentile, and a window without one
// drops the clause instead of printing a dash.
func TestTheFocusedPercentileIsNotCalledTheLongest(t *testing.T) {
	for _, tc := range []struct{ name, published, want string }{
		{"published", "95 min p95", "10% of sessions hit a context compaction. Focused time per session, where recorded: 95 min at the 95th percentile."},
		{"absent", "—", "10% of sessions hit a context compaction."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := index([]analyze.Result{{Name: "rhythm", Figures: []analyze.Figure{{Label: "focused time per session", Value: tc.published}}}})
			f := facts{focusedP95: focusedLength(v), compaction: num{v: 10, ok: true, s: "10%"}}
			got := classify(&f)
			if got.Name != "The Marathoner" || got.Flavor != tc.want {
				t.Errorf("archetype = %+v, want flavor %q", got, tc.want)
			}
			if all := everyLine(&f); strings.Contains(all, "Longest") || strings.Contains(all, "—") {
				t.Errorf("the card names a longest session or prints a dash:\n%s", all)
			}
		})
	}
}

// TestAMixedSessionIsNotDeniedItsTerminalOnTheCard: one of the starts such a session is recorded
// under may be a terminal.
func TestAMixedSessionIsNotDeniedItsTerminalOnTheCard(t *testing.T) {
	f := facts{scope: analyze.ScopeSessions([]store.SessionRow{{MixedEntrypoints: true}})}
	if want := "no session figure: none is recorded as run from a terminal alone"; scopeLimit(&f) != want {
		t.Errorf("limit = %q, want %q", scopeLimit(&f), want)
	}
}

// TestTheLimitFitsTheArtwork: the frames set the limit in at most three rows, about 100
// characters each at the smallest size, and drop what does not fit.
func TestTheLimitFitsTheArtwork(t *testing.T) {
	sessions := append(startedBy("claude-code", "", 1, time.Now()), startedBy("claude-code", "exec", 999, time.Now())...)
	cost := 1.0
	f := facts{sessions: 1, scope: analyze.ScopeSessions(sessions), cost: &cost, pricedCoverage: ">99%"}
	if got := limitLine(&f, true); runeLen(got) > 300 {
		t.Errorf("limit is %d characters, more than the frames hold: %q", runeLen(got), got)
	}
}
