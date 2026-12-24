package share

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/analyze"
	"github.com/assaio/assaio/internal/store"
)

// restarted is the sample window with every session's start replaced, and extra scripted and
// editor sessions beside them. The editor's start is a string only the source chose.
func restarted(t *testing.T, entrypoint string) analyze.Input {
	t.Helper()
	in := sampleInput(t)
	for i := range in.Sessions {
		in.Sessions[i].Entrypoint = entrypoint
	}
	for i := range in.Usage {
		in.Usage[i].Entrypoint = entrypoint
	}
	n := len(in.Sessions)
	for i := range n {
		other := in.Sessions[i]
		other.Entrypoint, other.Edits, other.Turns = "sdk-py", 0, 1
		if i%2 == 0 {
			other.Entrypoint = secret
		}
		in.Sessions = append(in.Sessions, other)
	}
	return in
}

// TestTheCardStatesTheScopeOfItsSessionFigures: the counts and shares are of one population, and
// every surface that leaves the machine says which and how much of the window it leaves out.
func TestTheCardStatesTheScopeOfItsSessionFigures(t *testing.T) {
	for _, tc := range []struct {
		name, entrypoint string
		noun, limit      string
		absent           string
	}{
		{"terminal sessions", "cli", "terminal sessions", "session figures: terminal sessions only, 50% of sessions left out · all launch methods: recorded tokens and lines, cost where priced", ""},
		{"no terminal session", "", "sessions", "session figures: only sessions with no start this build could read, which may include scripted runs, 50% of sessions left out · all launch methods: recorded tokens and lines, cost where priced", "terminal sessions"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := restarted(t, tc.entrypoint)
			a := Build(in, evaluated(&in), "last 30 days", Basis{ReadThrough: in.Now})
			if a.Rays.Total != 84 || a.Rays.Noun != tc.noun {
				t.Errorf("fingerprint draws %d %s, want the 84 counted %s", a.Rays.Total, a.Rays.Noun, tc.noun)
			}
			card := unwrapped(Text(&a))
			for name, body := range map[string]string{"limit": a.Limit, "text": card} {
				if !strings.Contains(body, tc.limit) {
					t.Errorf("%s = %q, want %q", name, body, tc.limit)
				}
			}
			if want := "84 of 168 in this window. That leaves out 84 (50%)"; !strings.Contains(card, want) {
				t.Errorf("card misses %q:\n%s", want, card)
			}
			if got := a.Scale[1]; got.Label != tc.noun || got.Value != "84" {
				t.Errorf("session count = %+v, want the 84 its shares are over", got)
			}
			if tc.absent != "" && strings.Contains(a.Post+card, tc.absent) {
				t.Errorf("card calls sessions with no readable start %q:\n%s", tc.absent, card)
			}
			var html bytes.Buffer
			if err := RenderHTML(&html, &a); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(html.String()+card+a.Post, secret) {
				t.Error("a recorded start value reached a public surface")
			}
		})
	}
}

// TestAWindowWithNothingInScopePrintsNoSessionFigure: a zero would say nobody ran a session.
func TestAWindowWithNothingInScopePrintsNoSessionFigure(t *testing.T) {
	in := restarted(t, "exec")
	a := Build(in, evaluated(&in), "last 30 days", Basis{ReadThrough: in.Now})
	if !strings.Contains(a.Limit, "no session figure: none is recorded as run from a terminal") {
		t.Errorf("Limit = %q, want the absence named", a.Limit)
	}
	for _, text := range []string{a.Hook.Line, a.Hook.Sub, a.Archetype.Flavor, a.Profile.Line} {
		if strings.Contains(text, "sessions") {
			t.Errorf("%q states a session figure over an empty scope", text)
		}
	}
	for _, s := range a.Scale {
		if s.Label == "sessions" && s.Value != "—" {
			t.Errorf("sessions = %q, want a dash", s.Value)
		}
	}
}

// TestEveryQuotedNumberIsPrinted: a rule or an archetype that fires on a figure has to print it. A
// parsed number that lost its published form renders as a blank inside the sentence.
func TestEveryQuotedNumberIsPrinted(t *testing.T) {
	results := []analyze.Result{
		{Name: "adoption", Figures: []analyze.Figure{{Label: "sessions/active-day", Value: "41.5"}}},
		{Name: "rhythm", Confidence: analyze.Confidence{Samples: 1}, Figures: []analyze.Figure{
			{Label: "off-hours", Value: "64%", Note: "outside 8:00-18:00 on a weekday, or any weekend hour"},
			{Label: "weekend", Value: "31%", Note: "of the same sessions; also counted in off-hours"},
			{Label: "focused time per session", Value: "95 min p95"},
		}},
	}
	now := time.Date(2026, 8, 17, 12, 0, 0, 0, time.UTC)
	in := analyze.Input{
		Sessions: []store.SessionRow{{SessionID: "a", Tool: "claude-code", Entrypoint: "cli"}},
		Now:      now, WindowStart: now.AddDate(0, 0, -30),
	}
	f := gather(&in, index(results))
	if f.sessionsPerDay.text() != "41.5" || f.weekend.text() != "31%" {
		t.Fatalf("sessions a day = %+v, weekend = %+v, want both in their published form", f.sessionsPerDay, f.weekend)
	}
	got := everyLine(&f)
	for _, want := range []string{
		"1 terminal sessions. 41.5 a day",
		"64% of my terminal sessions started outside 8:00-18:00 or on weekends.\n31% of the same sessions started on a weekend.",
		"1 terminal sessions across the window, an average of 41.5 a day on the days they ran.",
		"31% of my terminal sessions started on a weekend.\nFocused time per session, where recorded: 95 min at the 95th percentile.",
		"64% of terminal sessions started outside 8:00-18:00 or on weekends, and 31% on a weekend.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("card misses %q:\n%s", want, got)
		}
	}
}

// TestThePostCarriesTheScopeOfTheFiguresItQuotes: the post travels without the image, so a session
// share in it needs its scope there, and a post without one needs no such line.
func TestThePostCarriesTheScopeOfTheFiguresItQuotes(t *testing.T) {
	scope := analyze.ScopeSessions([]store.SessionRow{{Entrypoint: "cli"}, {Entrypoint: "exec"}})
	for _, tc := range []struct {
		name  string
		facts facts
		want  bool
	}{
		{"a session share", facts{conversational: num{v: 95, ok: true, s: "95%"}}, true},
		{"the widest lean is a session share", facts{offHours: num{v: 10, ok: true, s: "10%"}}, true},
		{"token shares only", facts{premium: num{v: 90, ok: true, s: "90%"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.facts
			f.scope, f.sessions = scope, 1
			a := Assay{Hook: pick(&f, false), Profile: buildProfile(&f)}
			got := post(&a, &f)
			if strings.Contains(got, "Session figures: terminal sessions only, 50% of sessions left out · all launch methods: recorded tokens and lines, cost where priced.") != tc.want {
				t.Errorf("scope stated = %v, want %v:\n%s", !tc.want, tc.want, got)
			}
		})
	}
}

// TestNoRuleReadsThePlanAsAReturn: usage at API prices over the plan's price is a ratio of two
// prices, and no opening line may present it as what the plan gave back.
func TestNoRuleReadsThePlanAsAReturn(t *testing.T) {
	f := facts{planCost: 200, multiple: "9x", apiEquiv: "~$1,800/mo", tokens: 5, tokensOK: true}
	if got := everyLine(&f) + pick(&f, false).Line; strings.Contains(got, "return") || strings.Contains(got, "plan value") {
		t.Errorf("the card presents the plan as a return:\n%s", got)
	}
}
