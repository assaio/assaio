package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
)

// TestSubscriptionFitComparesPlanToApiEquivalent covers a window above the plan price: with a plan
// cost configured, the validator projects the window's API-equivalent to a month and reports
// the ratio of the two prices.
func TestSubscriptionFitComparesPlanToApiEquivalent(t *testing.T) {
	usage := []store.UsageRow{
		{Day: "2026-07-10", Tool: "claude-code", Model: "claude-sonnet-4-5", Project: "web", In: 10_000_000, Out: 100_000_000},
	}
	in := BuildInput(usage, nil, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
	in.PlanMonthlyCost = 195 // one active day of ~$1530 projects to ~$45.9K/mo vs a $195 plan

	got := mustGet(t, subscriptionName).Analyze(in)
	if got.Read.Label != AbovePlanLabel {
		t.Fatalf("Read = %+v, want the side of the plan price named", got.Read)
	}
	joined := figureValues(got.Figures)
	if !strings.Contains(joined, "195") {
		t.Fatalf("Figures = %q, want the $195 plan cost", joined)
	}
	if !strings.Contains(joined, "x") {
		t.Fatalf("Figures = %q, want a ratio like 7.8x", joined)
	}
	if !strings.Contains(got.Takeaway, "the plan price per month") {
		t.Fatalf("Takeaway = %q, want the ratio to the plan price", got.Takeaway)
	}
}

// TestSubscriptionFitClaimsNoSaving: the API-equivalent is an estimate of the same usage at list
// price, not what anybody would have spent without the plan, so their difference is not a saving.
func TestSubscriptionFitClaimsNoSaving(t *testing.T) {
	for name, plan := range map[string]float64{"above the plan price": 195, "below the plan price": 1_000_000} {
		t.Run(name, func(t *testing.T) {
			usage := []store.UsageRow{
				{Day: "2026-07-10", Tool: "claude-code", Model: "claude-sonnet-4-5", Project: "web", In: 10_000_000, Out: 100_000_000},
			}
			in := BuildInput(usage, nil, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
			in.PlanMonthlyCost = plan
			got := mustGet(t, subscriptionName).Analyze(in)
			for _, f := range got.Figures {
				if f.Label == "vs API" || strings.HasPrefix(f.Value, "+$") || strings.HasPrefix(f.Value, "-$") {
					t.Errorf("figure %+v states a difference as money saved or lost", f)
				}
			}
			for _, banned := range []string{"saved", "over API cost", "return", "pays off", "PAYING", "bargain", "worth", "cheaper", "beats"} {
				if text := figureValues(got.Figures) + got.Takeaway + got.HowToRead + got.Describe + got.Read.Label; strings.Contains(text, banned) {
					t.Errorf("result says %q: %s", banned, text)
				}
			}
			for _, kept := range []string{"plan cost", "API-equivalent", UsagePerPlanLabel} {
				findFigure(t, got.Figures, kept)
			}
		})
	}
}

// TestSubscriptionFitGradesNeitherSide: a window using more per plan dollar is not a better one, so
// neither side may lead the report, carry a grade, or fill the gauge further.
func TestSubscriptionFitGradesNeitherSide(t *testing.T) {
	for name, plan := range map[string]float64{AbovePlanLabel: 195, BelowPlanLabel: 1_000_000} {
		t.Run(name, func(t *testing.T) {
			var usage []store.UsageRow
			for _, day := range []string{"2026-07-08", "2026-07-09", "2026-07-10", "2026-07-11"} {
				usage = append(usage, store.UsageRow{
					Day: day, Tool: deepTool, Model: "claude-sonnet-4-5", Project: "web", Granularity: "turn",
					In: 10_000_000, Out: 100_000_000,
				})
			}
			in := BuildInput(usage, nil, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
			in.PlanMonthlyCost = plan
			got := Evaluate(mustGet(t, subscriptionName), &in)
			if got.Read != (Read{Key: "neutral", Label: name}) || got.Purity != neutralPurity {
				t.Errorf("Read = %+v with purity %v, want the side named and neither graded", got.Read, got.Purity)
			}
			if !promotableConfidence(got.Confidence.Label) {
				t.Fatalf("confidence %q cannot lead whatever its read, so the ranking is not tested", got.Confidence.Label)
			}
			if ranked := Rank([]Result{got}); len(ranked) != 0 {
				t.Errorf("the ratio was promoted: %+v", ranked)
			}
		})
	}
}

// TestSubscriptionFitPromptsWhenUnconfigured covers the default state: with no plan cost
// configured, the validator still appears but prompts the user to set one.
func TestSubscriptionFitPromptsWhenUnconfigured(t *testing.T) {
	usage := []store.UsageRow{
		{Day: "2026-07-10", Tool: "claude-code", Model: "claude-sonnet-4-5", Project: "web", In: 1000, Out: 1000},
	}
	in := BuildInput(usage, nil, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
	got := mustGet(t, subscriptionName).Analyze(in)
	if !strings.Contains(got.Takeaway, "monthly_subscription_cost") {
		t.Fatalf("Takeaway = %q, want a prompt to configure the plan cost", got.Takeaway)
	}
}

// TestSubscriptionFitNamesNoSideBelowThePlanOnAFloor: usage with no price can only raise the cost,
// so a ratio under 1x over a partly priced window may belong on the other side of the plan price.
func TestSubscriptionFitNamesNoSideBelowThePlanOnAFloor(t *testing.T) {
	for _, tc := range []struct {
		name string
		plan float64
		want Read
	}{
		{"under the plan price", 1_000_000, reportedRead},
		{"over the plan price", 195, Read{Key: "neutral", Label: AbovePlanLabel}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var usage []store.UsageRow
			for _, day := range []string{"2026-07-08", "2026-07-09", "2026-07-10", "2026-07-11"} {
				for _, model := range []string{"claude-sonnet-4-5", "a-model-with-no-price"} {
					usage = append(usage, store.UsageRow{
						Day: day, Tool: deepTool, Model: model, Project: "web", Granularity: "turn",
						In: 10_000_000, Out: 100_000_000,
					})
				}
			}
			in := BuildInput(usage, nil, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
			in.PlanMonthlyCost = tc.plan
			got := Evaluate(mustGet(t, subscriptionName), &in)
			if got.Read != tc.want {
				t.Errorf("Read = %+v, want %+v", got.Read, tc.want)
			}
			if !strings.Contains(got.Takeaway, "the ratio is a floor") {
				t.Errorf("Takeaway = %q, want it to say the ratio is a floor", got.Takeaway)
			}
		})
	}
}
