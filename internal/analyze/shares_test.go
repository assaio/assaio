package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
)

// caveatNaming returns the caveat naming every one of names, "" when none does.
func caveatNaming(r *Result, names ...string) string {
	for _, c := range r.Caveats {
		all := true
		for _, n := range names {
			all = all && strings.Contains(c, n)
		}
		if all {
			return c
		}
	}
	return ""
}

// TestTokenShareVerdictsNameTheSourcesTheyLeaveOut: a share of counted tokens says nothing about a
// source with no counter, so a verdict made of such shares names the ones that ran.
func TestTokenShareVerdictsNameTheSourcesTheyLeaveOut(t *testing.T) {
	counted := store.UsageRow{Day: "2026-07-10", Tool: "claude-code", Model: "claude-sonnet-4-5", Project: "web", In: 600, Out: 200}
	agy := store.UsageRow{Day: "2026-07-10", Tool: "agy", ToolCalls: 3}
	tests := []struct {
		name  string
		rows  []store.UsageRow
		wants []string
	}{
		{"a source with no counter", []store.UsageRow{counted, agy}, []string{"agy"}},
		{"only a source with no counter", []store.UsageRow{agy}, []string{"agy"}},
		{
			"two of them, alphabetically",
			[]store.UsageRow{{Day: "2026-07-10", Tool: "retired"}, counted, agy},
			[]string{"agy", "retired"},
		},
		{"every source counts", []store.UsageRow{counted, {Day: "2026-07-10", Tool: "gemini-cli", Model: "gemini-3-pro"}}, nil},
		{"an undeclared source with tokens", []store.UsageRow{counted, {Day: "2026-07-10", Tool: "retired", In: 5}}, nil},
		{"no usage", nil, nil},
	}
	for _, name := range []string{coverageName, modelFitName} {
		for _, tt := range tests {
			t.Run(name+"/"+tt.name, func(t *testing.T) {
				in := BuildInput(tt.rows, nil, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
				got := mustGet(t, name).Analyze(in)
				if len(tt.wants) == 0 {
					prefix, _, _ := strings.Cut(uncountedCaveat([]string{"\x00"}), "\x00")
					if c := caveatNaming(&got, prefix); c != "" {
						t.Fatalf("caveat %q, want none when every source counts tokens", c)
					}
					return
				}
				if c := caveatNaming(&got, tt.wants...); c != uncountedCaveat(tt.wants) {
					t.Fatalf("Caveats = %q, want one naming %q in order", got.Caveats, tt.wants)
				}
			})
		}
	}
}

// TestTokenShareVerdictsRestOnDaysWithCountedTokens: a day on which only a source with no counter
// ran holds no evidence for a share of tokens, so it cannot lift a verdict over the sample floor.
func TestTokenShareVerdictsRestOnDaysWithCountedTokens(t *testing.T) {
	counted := func(day string) store.UsageRow {
		return store.UsageRow{Day: day, Tool: "claude-code", Model: "claude-sonnet-4-5", Project: "web", In: 600, Out: 200, Granularity: "turn"}
	}
	agy := func(day string) store.UsageRow { return store.UsageRow{Day: day, Tool: "agy", ToolCalls: 3} }
	tests := []struct {
		name  string
		rows  []store.UsageRow
		days  int
		unit  string
		label string
	}{
		{
			"one counted day beside two uncounted",
			[]store.UsageRow{counted("2026-07-10"), agy("2026-07-11"), agy("2026-07-12")},
			1, burnDayUnit, ConfidenceLow,
		},
		{
			"three counted days beside one uncounted",
			[]store.UsageRow{counted("2026-07-09"), counted("2026-07-10"), counted("2026-07-11"), agy("2026-07-12")},
			3, burnDayUnit, ConfidenceHigh,
		},
		{
			"both on the same days",
			[]store.UsageRow{counted("2026-07-10"), counted("2026-07-11"), counted("2026-07-12"), agy("2026-07-12")},
			3, "active days", ConfidenceHigh,
		},
		{
			"an undeclared source with tokens",
			[]store.UsageRow{{Day: "2026-07-10", Tool: "retired", Model: "claude-sonnet-4-5", In: 600, Out: 200}},
			1, "active days", ConfidenceLow,
		},
	}
	for _, name := range []string{coverageName, modelFitName, cacheName, subscriptionName, reasoningName} {
		for _, tt := range tests {
			t.Run(name+"/"+tt.name, func(t *testing.T) {
				in := BuildInput(tt.rows, nil, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
				got := Evaluate(mustGet(t, name), &in)
				if got.Confidence.Samples != tt.days || got.Confidence.Unit != tt.unit {
					t.Errorf("rests on %d %s, want %d %s", got.Confidence.Samples, got.Confidence.Unit, tt.days, tt.unit)
				}
				// Reasoning's label also carries its own reach, which claude-code gives none of.
				if name != reasoningName && got.Confidence.Label != tt.label {
					t.Errorf("Label = %q, want %q", got.Confidence.Label, tt.label)
				}
			})
		}
	}
}
