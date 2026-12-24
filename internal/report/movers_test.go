package report

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
)

// heldSpan is a prior window the store reaches back over.
var heldSpan = PriorSpan{
	Starts:       time.Date(2026, 7, 7, 0, 0, 0, 0, time.UTC),
	HistoryStart: time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC),
}

func count(n int64) *int64 { return &n }

// moversOf diffs two windows of raw usage the way the CLI does, and returns the rendered table.
func moversOf(t *testing.T, recent, prior []store.UsageRow, span PriorSpan) string {
	t.Helper()
	now, err := BuildEffectiveness(recent, table(), "project")
	if err != nil {
		t.Fatal(err)
	}
	was, err := BuildEffectiveness(prior, table(), "project")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := RenderMovers(&buf, Movers(now, was, span), "project", span); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// tableCells returns the trimmed cells of the table row whose first cell is name.
func tableCells(t *testing.T, out, name string) []string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		if cells[0] == name {
			return cells
		}
	}
	t.Fatalf("no row %q in:\n%s", name, out)
	return nil
}

// TestRenderMoversMarksUnpricedGroups guards the honesty rule: a group whose cost excludes
// unpriced usage must carry the "*" marker and footnote, not present a bare number a reader
// would take for the whole cost.
func TestRenderMoversMarksUnpricedGroups(t *testing.T) {
	c := func(f float64) *float64 { return &f }
	recent := []EffRow{{Group: "web", Cost: c(10), LinesAdded: 100, HasUnpriced: true, TokensTotal: 400, UnpricedTokens: 100}}
	prior := []EffRow{{Group: "web", Cost: c(3), LinesAdded: 40, TokensTotal: 100}}

	var buf bytes.Buffer
	if err := RenderMovers(&buf, Movers(recent, prior, heldSpan), "project", heldSpan); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	// The share is the recent window's, named, because that is the window the marked columns
	// are drawn from: 100 of its 400 tokens carry no price. Pooling in the prior window's 100
	// priced tokens would report 20% and understate the blindness of the figures it legends.
	if !strings.Contains(out, "*") || !strings.Contains(out, "cost excludes 25.0% of the recent window's tokens") {
		t.Fatalf("unpriced mover must be marked with * and a quantified footnote, got:\n%s", out)
	}
}

func TestMoversDiffsAndSortsByCostDelta(t *testing.T) {
	recent := []EffRow{
		{Group: "web", Cost: cost(10), LinesAdded: 100, LineCapable: true},
		{Group: "api", Cost: cost(5), LinesAdded: 50, LineCapable: true},
		{Group: "new", Cost: cost(8), LinesAdded: 30, LineCapable: true}, // only in recent
		{Group: "unpriced", LinesAdded: 5, LineCapable: true, HasUnpriced: true},
	}
	prior := []EffRow{
		{Group: "web", Cost: cost(3), LinesAdded: 40, LineCapable: true},
		{Group: "api", Cost: cost(6), LinesAdded: 55, LineCapable: true},
		{Group: "gone", Cost: cost(2), LinesAdded: 10, LineCapable: true}, // only in prior
	}
	want := []struct {
		group   string
		costNow *float64
		dCost   *float64
		dLines  *int64
	}{
		{"new", cost(8), cost(8), count(30)},
		{"web", cost(10), cost(7), count(60)},
		{"gone", cost(0), cost(-2), count(-10)},
		{"api", cost(5), cost(-1), count(-5)},
		// No measurable change sorts below every measured one.
		{"unpriced", nil, nil, count(5)},
	}
	got := Movers(recent, prior, heldSpan)
	if len(got) != len(want) {
		t.Fatalf("want %d mover rows (union of both windows), got %d", len(want), len(got))
	}
	for i, w := range want {
		g := got[i]
		if g.Group != w.group || !same(g.Now.Cost, w.costNow) || !same(g.DeltaCost, w.dCost) || !same(g.DeltaLines, w.dLines) {
			t.Errorf("mover %d = %+v, want %+v", i, g, w)
		}
	}
}

func same[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// TestMoversRenderAbsenceAsADash: a group with no price has no cost to compare, and a source that
// records no changed line has no line count, so neither prints a zero or a change from one.
func TestMoversRenderAbsenceAsADash(t *testing.T) {
	const priced = "claude-opus-4-5"
	usage := func(tool, model string, lines int64) []store.UsageRow {
		return []store.UsageRow{{Project: "p", Tool: tool, Model: model, In: 1_000_000, LinesAdded: lines}}
	}
	tests := []struct {
		name          string
		recent, prior []store.UsageRow
		want          []string
	}{
		{"unpriced in both windows", usage("claude-code", "unknown", 9), usage("claude-code", "unknown", 4), []string{"p", "—*", "—*", "+5", "9"}},
		{"unpriced only before", usage("claude-code", priced, 9), usage("claude-code", "unknown", 4), []string{"p", "—*", "5.00*", "+5", "9"}},
		{"a source recording no lines", usage("gemini-cli", priced, 0), usage("gemini-cli", priced, 0), []string{"p", "0.00", "5.00", "—", "—"}},
		{"lines measured only now", usage("claude-code", priced, 9), usage("gemini-cli", priced, 0), []string{"p", "0.00", "5.00", "—", "9"}},
		{"new, from a source recording no lines", usage("gemini-cli", priced, 0), nil, []string{"p", "+5.00", "5.00", "—", "—"}},
		{"dropped, and never priced", nil, usage("claude-code", "unknown", 4), []string{"p", "—*", "—*", "-4", "0"}},
		{"measured on both sides", usage("claude-code", priced, 0), usage("claude-code", priced, 0), []string{"p", "0.00", "5.00", "0", "0"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := moversOf(t, tt.recent, tt.prior, heldSpan)
			got := tableCells(t, out, "p")
			dashed := false
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("cells = %q, want %q", got, tt.want)
					break
				}
				dashed = dashed || strings.HasPrefix(tt.want[i], "—")
			}
			if strings.Contains(out, moverAbsenceNote) != dashed {
				t.Errorf("the dash must be explained exactly where one is printed:\n%s", out)
			}
		})
	}
}

// TestMoversNameASourceWithNoTokenCounter: usage that can never be priced is not a model the
// table has yet to carry, whichever of the two windows it falls in.
func TestMoversNameASourceWithNoTokenCounter(t *testing.T) {
	agy := []store.UsageRow{{Project: "p", Tool: "agy", Edits: 2}}
	for name, windows := range map[string][2][]store.UsageRow{"now": {agy, nil}, "before": {nil, agy}} {
		t.Run(name, func(t *testing.T) {
			if out := moversOf(t, windows[0], windows[1], heldSpan); !strings.Contains(out, "publishes no token counter") {
				t.Fatalf("want the real reason nothing priced:\n%s", out)
			}
		})
	}
}

// TestMoversWithholdAChangeTheStoreCannotSupport: a store that begins inside the prior window
// held part of the base, so its own age must not read as growth.
func TestMoversWithholdAChangeTheStoreCannotSupport(t *testing.T) {
	recent := []store.UsageRow{{Project: "p", Tool: "claude-code", Model: "claude-opus-4-5", In: 1_000_000, LinesAdded: 9}}
	starts := heldSpan.Starts
	measured := []string{"p", "+5.00", "5.00", "+9", "9"}
	withheld := []string{"p", "—", "5.00", "—", "9"}
	tests := []struct {
		name    string
		history time.Time
		want    []string
		note    string
	}{
		{"history reaches past the window", starts.AddDate(0, 0, -1), measured, ""},
		{"history begins on its first day", starts.Add(20 * time.Hour), measured, ""},
		{"history begins inside it", starts.AddDate(0, 0, 1), withheld, "history begins 2026-07-08 and the prior window starts 2026-07-07"},
		{"history could not be read", time.Time{}, withheld, "could not be read"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := moversOf(t, recent, nil, PriorSpan{Starts: starts, HistoryStart: tt.history})
			if got := tableCells(t, out, "p"); strings.Join(got[:5], "|") != strings.Join(tt.want, "|") {
				t.Errorf("cells = %q, want %q", got, tt.want)
			}
			if withholds := strings.Contains(out, "Changes are withheld"); withholds != (tt.note != "") || !strings.Contains(out, tt.note) {
				t.Errorf("want the note %q:\n%s", tt.note, out)
			}
		})
	}
}

// TestMoversWithholdAChangeOneSourceCannotSupport: a source whose own records begin after the prior
// window does had no base in it, however far back another source reaches.
func TestMoversWithholdAChangeOneSourceCannotSupport(t *testing.T) {
	const model = "claude-opus-4-5"
	starts := heldSpan.Starts
	codex := store.UsageRow{Project: "old", Tool: "codex", Model: model, In: 1_000_000, LinesAdded: 4}
	claude := store.UsageRow{Project: "new", Tool: "claude-code", Model: model, In: 1_000_000, LinesAdded: 9}
	shared := claude
	shared.Project = "old"
	held, late := []string{"5.00", "+4", "4"}, []string{"5.00", "—", "9"}
	tests := []struct {
		name        string
		claudeFrom  time.Time
		recent      []store.UsageRow
		old, new    []string
		note        string
		notWithheld bool
	}{
		{
			"one source starts after the span", starts.AddDate(0, 0, 9),
			[]store.UsageRow{codex, claude},
			append([]string{"old", "+5.00"}, held...), append([]string{"new", "—"}, late...),
			"prior window's start, 2026-07-07: claude-code (from 2026-07-16).", false,
		},
		{
			"a group mixing it with an older source", starts.AddDate(0, 0, 1),
			[]store.UsageRow{codex, shared, claude},
			[]string{"old", "—", "10.00", "—", "13"},
			append([]string{"new", "—"}, late...),
			"claude-code (from 2026-07-08).", false,
		},
		{
			"its start could not be read",
			time.Time{},
			[]store.UsageRow{codex, claude},
			append([]string{"old", "+5.00"}, held...), append([]string{"new", "—"}, late...),
			"claude-code (start unknown).", false,
		},
		{
			"every source reaches back", starts,
			[]store.UsageRow{codex, claude},
			append([]string{"old", "+5.00"}, held...),
			[]string{"new", "+5.00", "5.00", "+9", "9"},
			"", true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			span := heldSpan.PerSource(map[string]time.Time{"codex": heldSpan.HistoryStart, "claude-code": tt.claudeFrom}, tt.recent, "project")
			out := moversOf(t, tt.recent, nil, span)
			for _, want := range [][]string{tt.old, tt.new} {
				if got := tableCells(t, out, want[0]); !slices.Equal(got[:5], want) {
					t.Errorf("cells = %q, want %q", got, want)
				}
			}
			said := strings.Count(out, "Changes are withheld")
			if tt.notWithheld && said != 0 || !tt.notWithheld && said != 1 || !strings.Contains(out, tt.note) {
				t.Errorf("want the note %q once:\n%s", tt.note, out)
			}
		})
	}
}

// TestMoversStateTheirLayers: a line count and a cost are measured on different layers.
func TestMoversStateTheirLayers(t *testing.T) {
	rows := []store.UsageRow{{Project: "p", Tool: "claude-code", Model: "claude-opus-4-5", In: 1_000_000, LinesAdded: 9}}
	if out := moversOf(t, rows, rows, heldSpan); strings.Count(out, effLayerNote) != 1 {
		t.Fatalf("want the layer note once:\n%s", out)
	}
}
