package digest

import (
	"strings"
	"testing"

	"github.com/assaio/assaio/internal/analyze"
	"github.com/assaio/assaio/internal/pricing"
	"github.com/assaio/assaio/internal/store"
)

// TestTheFirstDigestWithholdsLinesNothingMeasured: the first digest states the window by the
// same rule every later one does, so a source recording no lines is not an AI that wrote none.
func TestTheFirstDigestWithholdsLinesNothingMeasured(t *testing.T) {
	tests := []struct {
		name    string
		capable bool
		lines   int64
		want    string
	}{
		{"no source records lines", false, 0, "— AI-written lines"},
		{"a measured zero", true, 0, "0 AI-written lines"},
		{"measured", true, 40, "40 AI-written lines"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := Compare(&Snapshot{Window: "7d", TakenAt: at(11), LinesCapable: tt.capable, Lines: tt.lines}, nil, nil)
			if md := d.Markdown(); !strings.Contains(md, ", "+tt.want) {
				t.Fatalf("want %q in:\n%s", tt.want, md)
			}
		})
	}
}

// TestAWindowWithNoTokenCounterHasNoTokenTotal: a source that publishes no token counter was used
// all the same, so its window states no token figure and no movement to or from one.
func TestAWindowWithNoTokenCounterHasNoTokenTotal(t *testing.T) {
	ran := func(tool string, tokens int64) []store.UsageRow {
		return []store.UsageRow{{Project: "web", Tool: tool, Model: "m", In: tokens, Edits: 1}}
	}
	tests := []struct {
		name      string
		prev, now []store.UsageRow
		want      []string
	}{
		{"first run, no counter", nil, ran("agy", 0), []string{"This window: — tokens"}},
		{"first run, a measured zero", nil, ran("claude-code", 0), []string{"This window: 0 tokens"}},
		{"no counter in either", ran("agy", 0), ran("agy", 0), []string{"| tokens | — | — | — |"}},
		{"counter only before", ran("claude-code", 50), ran("agy", 0), []string{"| tokens | 50 | — | — |", "| m | 50 | — | — |"}},
		{"counter only now", ran("agy", 0), ran("claude-code", 50), []string{"| tokens | — | 50 | — |", "| m | — | 50 | — |"}},
		{"a counter in both", ran("claude-code", 50), ran("claude-code", 0), []string{"| tokens | 50 | 0 | -100% |", "| m | 50 | 0 | -100% |"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var prev *Snapshot
			if tt.prev != nil {
				s := usageSnapshot(4, tt.prev...)
				prev = &s
			}
			now := usageSnapshot(11, tt.now...)
			d := Compare(&now, prev, nil)
			md := d.Markdown()
			for _, want := range tt.want {
				if !strings.Contains(md, want) {
					t.Errorf("want %q in:\n%s", want, md)
				}
			}
		})
	}
}

func usageSnapshot(day int, rows ...store.UsageRow) Snapshot {
	in := analyze.BuildInput(rows, nil, pricing.Table{}, at(day), 0, analyze.Delegation{})
	in.ParsedBy = "same"
	return Take(&in, nil, &Options{Window: "7d", At: at(day)})
}

// TestAnActiveProjectIsNotGone: a project is new or gone only when it ran in one run and not the
// other. One that ran and wrote nothing measured zero, and one whose source records no lines
// measured nothing.
func TestAnActiveProjectIsNotGone(t *testing.T) {
	ran := func(tool string, lines int64) []store.UsageRow {
		return []store.UsageRow{{Project: "web", Tool: tool, Model: "m", In: 10, LinesAdded: lines}}
	}
	tests := []struct {
		name      string
		prev, now []store.UsageRow
		want      string
	}{
		{"active with no lines this window", ran("claude-code", 50), ran("claude-code", 0), "| web | 50 | 0 | -100% |"},
		{"active with no lines last window", ran("claude-code", 0), ran("claude-code", 50), "| web | 0 | 50 | up from 0 |"},
		{"no usage this window", ran("claude-code", 50), nil, "| web *(gone)* | 50 | 0 | gone |"},
		{"no usage last window", nil, ran("claude-code", 50), "| web *(new)* | 0 | 50 | new |"},
		{"moved to a source recording no lines", ran("claude-code", 50), ran("gemini-cli", 0), "| web | 50 | — | — |"},
		{"moved from a source recording no lines", ran("gemini-cli", 0), ran("claude-code", 50), "| web | — | 50 | — |"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prev, now := usageSnapshot(4, tt.prev...), usageSnapshot(11, tt.now...)
			d := Compare(&now, &prev, nil)
			if md := d.Markdown(); !strings.Contains(md, tt.want) {
				t.Fatalf("want %q in:\n%s", tt.want, md)
			}
		})
	}
}

// TestAChangeOfUnknownSizeRanksLast: the project list is ordered by how much moved, which a
// project measured in only one of the two runs cannot say.
func TestAChangeOfUnknownSizeRanksLast(t *testing.T) {
	prev := usageSnapshot(
		4,
		store.UsageRow{Project: "switched", Tool: "claude-code", Model: "m", LinesAdded: 900},
		store.UsageRow{Project: "web", Tool: "claude-code", Model: "m", LinesAdded: 10},
	)
	now := usageSnapshot(
		11,
		store.UsageRow{Project: "switched", Tool: "gemini-cli", Model: "m"},
		store.UsageRow{Project: "web", Tool: "claude-code", Model: "m", LinesAdded: 12},
	)
	d := Compare(&now, &prev, nil)
	if len(d.Projects) != 2 || d.Projects[0].Name != "web" || !d.Projects[1].NowUnmeasured {
		t.Fatalf("projects = %+v, want web first and the unmeasured project last", d.Projects)
	}
}

// TestAnUnmeasuredDimensionDidNotHoldStill: a model whose sources count no token has no movement to
// deny, so the list says what is missing instead of saying nothing moved.
func TestAnUnmeasuredDimensionDidNotHoldStill(t *testing.T) {
	row := func(tool, model string, tokens int64) store.UsageRow {
		return store.UsageRow{Project: "web", Tool: tool, Model: model, In: tokens}
	}
	const reason = "in one or both runs, no source for that model or project records tokens"
	tests := []struct {
		name         string
		prev, now    []store.UsageRow
		want, absent string
	}{
		{"nothing measured", []store.UsageRow{row("agy", "a", 0)}, []store.UsageRow{row("agy", "a", 0)}, "— No row can be compared: " + reason, "othing moved"},
		{
			"some measured, none moved",
			[]store.UsageRow{row("agy", "a", 0), row("claude-code", "m", 50)},
			[]store.UsageRow{row("agy", "a", 0), row("claude-code", "m", 50)},
			"Nothing that was measured in both runs moved.\n\n1 left out: " + reason, "Nothing moved",
		},
		{
			"some measured, one moved",
			[]store.UsageRow{row("agy", "a", 0), row("claude-code", "m", 50)},
			[]store.UsageRow{row("agy", "a", 0), row("claude-code", "m", 60)},
			"| m | 50 | 60 | +20% |\n\n1 left out: " + reason, "othing",
		},
		{"measured and still", []store.UsageRow{row("claude-code", "m", 50)}, []store.UsageRow{row("claude-code", "m", 50)}, "Nothing moved.", "left out"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prev, now := usageSnapshot(4, tt.prev...), usageSnapshot(11, tt.now...)
			d := Compare(&now, &prev, nil)
			got := moverSection("Models, by tokens", "tokens", d.Models)
			if !strings.Contains(got, tt.want) || strings.Contains(got, tt.absent) || !strings.HasSuffix(got, ".\n\n") {
				t.Fatalf("want %q and no %q in:\n%s", tt.want, tt.absent, got)
			}
		})
	}
}

// TestTheSessionCountStatesItsPopulation: the reads beside it are over a narrower one.
func TestTheSessionCountStatesItsPopulation(t *testing.T) {
	now := Snapshot{Window: "7d", TakenAt: at(11), Sessions: 12}
	first := Compare(&now, nil, nil)
	if md := first.Markdown(); !strings.Contains(md, "across 12 sessions, scripted runs included.") {
		t.Errorf("first digest names no population:\n%s", md)
	}
	next := Compare(&now, &Snapshot{Window: "7d", TakenAt: at(4), Sessions: 6}, nil)
	if md := next.Markdown(); !strings.Contains(md, "| sessions, scripted runs included | 6 | 12 |") {
		t.Errorf("table names no population:\n%s", md)
	}
}

// TestChangingSidesOfThePlanPriceIsNoVerdictChange: neither side is better, so a busier window
// crossing the plan price has no read that moved.
func TestChangingSidesOfThePlanPriceIsNoVerdictChange(t *testing.T) {
	read := func(day int, plan float64) Snapshot {
		usage := []store.UsageRow{{Day: "2026-07-10", Tool: "claude-code", Model: "m", Project: "web", In: 1000}}
		in := analyze.BuildInput(usage, nil, pricing.Table{"m": {Input: 1e-3}}, at(day), 0, analyze.Delegation{})
		in.PlanMonthlyCost = plan
		for _, v := range analyze.Validators() {
			if v.Name() == "subscription-fit" {
				return Take(&in, []analyze.Result{analyze.Evaluate(v, &in)}, &Options{Window: "7d", At: at(day)})
			}
		}
		t.Fatal("no subscription-fit validator")
		return Snapshot{}
	}
	prev, now := read(4, 1e9), read(11, 1e-9)
	if d := Compare(&now, &prev, nil); len(d.Verdicts) != 0 {
		t.Errorf("verdicts = %+v, want none", d.Verdicts)
	}
}
