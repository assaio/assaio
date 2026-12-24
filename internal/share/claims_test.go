package share

import (
	"strings"
	"testing"

	"github.com/assaio/assaio/internal/store"
)

// everyLine renders every sentence the card can open with or print about f, whichever hook wins.
func everyLine(f *facts) string {
	var out []string
	for i := range rules {
		if rules[i].at(f).ok {
			out = append(out, rules[i].line(f), rules[i].sub(f))
		}
	}
	for i := range kinds {
		out = append(out, kinds[i].flavor(f))
	}
	for _, ax := range buildProfile(f).Axes {
		out = append(out, ax.Value)
	}
	for _, s := range ledgerStats(f) {
		out = append(out, s.Label+" "+s.Value+" "+s.Note)
	}
	return strings.Join(out, "\n")
}

// TestTheCardClaimsOnlyWhatIsRecorded: no source records an approval, so a call that was not
// declined proves nothing; and a sub-agent share is measured in tokens, not in work.
func TestTheCardClaimsOnlyWhatIsRecorded(t *testing.T) {
	calls := func(tool string, rejected int64) num {
		return declinedCalls([]store.UsageRow{{Tool: tool, ToolCalls: 30_000, Rejected: rejected}, {Tool: "codex", ToolCalls: 5}})
	}
	tests := []struct {
		name     string
		declined num
		want     string
		absent   string
	}{
		{"declined calls are recorded", calls("claude-code", 1200), "I declined 1,200", ""},
		{"none was declined", calls("claude-code", 0), "I declined 0", ""},
		{"no source records a refusal", calls("gemini-cli", 0), "30,000 tool calls", "declined"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := everyLine(&facts{
				sessions: 40, tokens: 5000, tokensOK: true, toolCalls: 30_000, rejections: tt.declined,
				delegation: num{v: 30, ok: true, s: "30%"}, conversational: num{v: 95, ok: true, s: "95%"},
				offHours: num{v: 95, ok: true, s: "95%"},
			})
			if !strings.Contains(got, tt.want) || tt.absent != "" && strings.Contains(got, tt.absent) {
				t.Errorf("want %q and not %q in:\n%s", tt.want, tt.absent, got)
			}
			for _, claim := range []string{"approved", "of my work", "of work", "of the work", "never watched", "touch", "working hours", "every active day"} {
				if strings.Contains(got, claim) {
					t.Errorf("the card claims %q, which nothing records:\n%s", claim, got)
				}
			}
			for _, share := range []string{"30% of my tokens", "30% of the tokens", "30% of tokens"} {
				if !strings.Contains(got, share) {
					t.Errorf("want the delegation share stated as %q:\n%s", share, got)
				}
			}
		})
	}
}

// TestThePlanFigureCarriesNoSaving: what the same usage would have cost another way is a
// counterfactual, so the card states the two sides and their ratio and never their difference.
func TestThePlanFigureCarriesNoSaving(t *testing.T) {
	tests := []struct {
		name string
		f    facts
		want string
	}{
		{"above the plan price", facts{planCost: 200, multiple: "2.5x", pricedCoverage: "100%", apiEquiv: "~$500/mo"}, "$200/mo plan against ~$500/mo projected at API prices"},
		{"below the plan price", facts{planCost: 200, multiple: "0.5x", belowPlan: true, pricedCoverage: "100%", apiEquiv: "~$100/mo"}, "$200/mo plan against ~$100/mo projected at API prices; usage is below the plan price"},
		{"a floor may be above it", facts{planCost: 200, multiple: "0.5x", belowPlan: true, pricedCoverage: "60%", apiEquiv: "~$100/mo"}, "$200/mo plan against ~$100/mo projected at API prices"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ledgerStats(&tt.f)
			if len(got) != 1 || got[0].Value != tt.f.multiple || got[0].Note != tt.want {
				t.Fatalf("ledger = %+v, want the multiple with note %q", got, tt.want)
			}
		})
	}
}

// TestThePlanNoteFollowsTheReportsSide: the card reads which side of the plan price the window is on
// from the report, and quotes the ratio the report prints.
func TestThePlanNoteFollowsTheReportsSide(t *testing.T) {
	for _, tc := range []struct {
		name  string
		plan  float64
		below bool
	}{{"above", 1, false}, {"below", 1_000_000, true}} {
		t.Run(tc.name, func(t *testing.T) {
			in := sampleInput(t)
			in.PlanMonthlyCost = tc.plan
			for _, s := range Build(in, evaluated(&in), "last 30 days", Basis{ReadThrough: in.Now}).Ledger {
				if s.Label == "usage / plan price" {
					if got := strings.Contains(s.Note, "below the plan price"); s.Value == "" || got != tc.below {
						t.Errorf("ledger = %+v, want below = %v", s, tc.below)
					}
					return
				}
			}
			t.Fatal("the ledger carries no plan ratio")
		})
	}
}
