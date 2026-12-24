package share

import "github.com/assaio/assaio/internal/humanize"

func ledgerStats(f *facts) []Stat {
	var out []Stat
	if f.linesOK {
		out = append(out, Stat{Label: "lines the AI wrote", Value: humanize.Int(f.lines)})
	}
	if f.perHundred != "" {
		out = append(out, Stat{Label: "per 100 lines", Value: f.perHundred, Note: perHundredNote(f)})
	}
	switch {
	case f.multiple != "":
		out = append(out, Stat{Label: "usage / plan price", Value: f.multiple, Note: planNote(f)})
	case f.cost != nil:
		out = append(out, Stat{Label: "at API prices", Value: humanize.USDCompact(*f.cost), Note: "an estimate, not a bill"})
	}
	// Three, deliberately: both renderers draw the whole slice, so the list is bounded here
	// rather than sliced at the edge. Rework is not dropped -- it is the "first try — reworks"
	// axis on the profile frame, where it sits beside the reserve it belongs to.
	return out
}

// planNote sets the plan's price against the usage it is compared with. Below 1x the multiple
// alone reads as more than the plan at a glance, so the direction travels with it -- unless the
// cost is a floor, where the unpriced usage could put the window on the other side.
func planNote(f *facts) string {
	note := "$" + humanize.USD(f.planCost) + "/mo plan against " + f.apiEquiv + " projected at API prices"
	if f.belowPlan && f.costIsComplete() {
		note += "; usage is below the plan price"
	}
	return note
}

// perHundredNote says what the ratio covers. It divides priced usage from the sources that
// record lines, so it is never a floor the way the cost is; when it leaves usage out, the note
// says how much.
func perHundredNote(f *facts) string {
	const estimate = "an estimate at public API prices, not a bill"
	b := &f.lineRate
	if !b.LeavesOut() {
		return estimate
	}
	left := b.LineBlindTokens + b.UnpricedLineTokens + b.SharedTokens
	return estimate + "; based only on priced usage from sources that record lines; " +
		humanize.Percent(float64(left)/float64(left+b.Tokens)) + " of tokens left out"
}

// perHundred is the cost efficiency figure the effectiveness report already publishes per
// project, over the same line-rate basis `status` divides -- the one figure a card is
// incomplete without, because it is the answer to the criticism the whole category attracts.
func perHundred(f *facts) string {
	r := f.lineRate.Per100()
	if r == nil || !f.linesOK {
		return ""
	}
	// USDCell keeps the cents this figure lives in, where USDCompact would round $4.19 to "$4",
	// and states a bound below its floor rather than rounding to zero.
	return "$" + humanize.USDCell(*r)
}
