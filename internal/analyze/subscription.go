package analyze

import (
	"strconv"

	"github.com/assaio/assaio/internal/layer"

	"github.com/assaio/assaio/internal/humanize"
)

const (
	subscriptionName      = "subscription-fit"
	subscriptionTitle     = "Subscription Fit"
	subscriptionDescribe  = "This compares the estimated cost of 30 calendar days of usage at public API prices with the monthly plan price you configured."
	subscriptionHowToRead = "assaio projects this window's API-equivalent cost to 30 calendar days -- including idle days -- and divides it by the configured plan price. Above 1x, the estimated monthly API cost is above the plan price. Below 1x, the estimate is lower. The API figure uses public pay-as-you-go prices and is not a bill. Neither side gets a better grade. The log cannot show what you would have used without the plan."
)

// UsagePerPlanLabel names the figure Subscription Fit exists for, a ratio of two prices.
const UsagePerPlanLabel = "usage / plan price"

// The two sides of the plan price. Both reads are neutral: more usage per plan dollar is neither
// a better nor a worse window, so nothing may rank, promote or colour on the side.
const (
	AbovePlanLabel = "ABOVE PLAN"
	BelowPlanLabel = "BELOW PLAN"
)

// planUnsetRead is the neutral faceplate shown when usage exists but no plan cost is
// configured -- the validator still appears, prompting the user to set one.
var planUnsetRead = Read{Key: "neutral", Label: "SET PLAN"}

func init() { Register(subscriptionValidator{}) }

// subscriptionValidator compares the window's API-equivalent estimate (projected to a month)
// with the configured plan cost. It states their ratio and nothing further: what the usage
// would have cost another way is a counterfactual, so the ratio is neither a saving nor a return.
type subscriptionValidator struct{}

func (subscriptionValidator) Name() string       { return subscriptionName }
func (subscriptionValidator) Title() string      { return subscriptionTitle }
func (subscriptionValidator) Describe() string   { return subscriptionDescribe }
func (subscriptionValidator) Layer() layer.Layer { return layer.Activity } // the plan price against the API-equivalent cost of the same activity

// WindowScoped: the plan price covers the whole window, not one project's share of it.
func (subscriptionValidator) WindowScoped() {}

//nolint:gocritic // Input is a small value bundle required by the Validator interface; analyzed once per CLI run, not a hot path.
func (subscriptionValidator) Analyze(in Input) Result {
	r := Result{Name: subscriptionName, Title: subscriptionTitle, Describe: subscriptionDescribe, HowToRead: subscriptionHowToRead}
	if r.uncounted(&in, burnDayUnit, "No source in this window counts tokens, so the flat plan's price cannot be compared with the cost of usage at API prices.") {
		return r
	}
	if in.Totals.Tokens == 0 {
		r.noData("active days", "No usage in this window.")
		return r
	}

	r.restsOn(tokenDays(&in))
	apiMonthly, priced := projectedMonthlyCost(&in)
	if in.PlanMonthlyCost <= 0 {
		r.Read = planUnsetRead
		if priced {
			r.Figures = []Figure{{Label: "API-equivalent", Value: "~$" + humanize.USD(apiMonthly) + "/mo", Note: "projected estimate"}}
		}
		r.Takeaway = "Set config.pricing.monthly_subscription_cost to compare your flat plan's price with this window's usage at API prices."
		r.Caveats = []string{"The API-equivalent $ is an estimate at public pay-as-you-go prices, not your actual bill."}
		return r
	}
	if !priced {
		// Nothing in the window carries a price, so the comparison the verdict is about has
		// no side to stand on -- a declared zero reach, not a thin one.
		r.covering(0)
		r.Read = noDataRead
		r.Takeaway = "No priced usage this window to compare against the plan."
		return r
	}

	multiple := apiMonthly / in.PlanMonthlyCost
	_, pricedShare, _ := coverageShares(&in)
	r.Read = planRead(multiple, pricedShare >= 1)
	r.Purity = neutralPurity
	r.Figures = []Figure{
		{Label: "plan cost", Value: "$" + humanize.USD(in.PlanMonthlyCost) + "/mo", Note: "configured flat rate"},
		{Label: "API-equivalent", Value: "~$" + humanize.USD(apiMonthly) + "/mo", Note: "projected estimate"},
		{Label: UsagePerPlanLabel, Value: planMultiple(multiple), Note: "projected API cost / plan cost"},
		{
			Label: "projected from", Value: humanize.Days(ProjectionSpan(&in)),
			Note: "the span behind the monthly figures",
		},
	}
	r.Takeaway = subscriptionTakeaway(multiple, pricedShare >= 1)
	r.Caveats = []string{
		"The API-equivalent $ is an estimate at public pay-as-you-go prices, not your actual bill.",
		"The projection uses the span shown under 'projected from' -- idle days included -- to estimate 30 calendar days of usage. It excludes usage of unpriced models. A floor below 1x leaves the comparison open.",
	}
	return r
}

// projectedMonthlyCost scales the window's API-equivalent cost to a month (MonthlyRate), so a
// partial window isn't compared against a full month's plan price at face value. priced is
// false when nothing in the window had a known price.
func projectedMonthlyCost(in *Input) (cost float64, priced bool) {
	if in.Totals.Cost == nil {
		return 0, false
	}
	return MonthlyRate(*in.Totals.Cost, in), true
}

// planRead names the side of the plan price the ratio falls on. While some usage has no price the
// cost is a floor, and what is missing can only raise it: above the plan the side stands, below it
// the side is not known and is not named.
func planRead(multiple float64, complete bool) Read {
	switch {
	case multiple >= 1:
		return Read{Key: "neutral", Label: AbovePlanLabel}
	case !complete:
		return reportedRead
	default:
		return Read{Key: "neutral", Label: BelowPlanLabel}
	}
}

func subscriptionTakeaway(multiple float64, complete bool) string {
	if !complete {
		return "At public API prices, the priced part of this window's usage projects to about " + planMultiple(multiple) +
			" the plan price per month. Some usage has no price, so the ratio is a floor."
	}
	return "At public API prices, this window's usage projects to about " + planMultiple(multiple) + " the plan price per month."
}

// planMultiple renders the API-equiv/plan ratio: "134x", or "2.3x" below ten.
func planMultiple(m float64) string {
	if m >= 10 {
		return strconv.FormatFloat(m, 'f', 0, 64) + "x"
	}
	return strconv.FormatFloat(m, 'f', 1, 64) + "x"
}
