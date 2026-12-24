package analyze

import (
	"fmt"
	"strconv"

	"github.com/assaio/assaio/internal/layer"
	"github.com/assaio/assaio/internal/report"

	"github.com/assaio/assaio/internal/humanize"
)

const (
	modelFitName     = "model-fit"
	modelFitTitle    = "Model Fit"
	modelFitDescribe = "Premium vs. cheaper model token share, lines-per-token contrast, and real sub-agent delegation share."
	// modelFitHowToRead is Result.HowToRead for this validator -- see its doc comment. It names
	// `reprice` because this metric states a share and stops there: what the mix would cost
	// against another table is arithmetic that has to carry a span, an assumed cache mix and an
	// unpriced margin, and that is the surface which carries them.
	modelFitHowToRead = "High premium-model share isn't wrong, but routine edits and boilerplate are often just as good on cheaper models -- a place to trim spend without losing output. What that mix would cost against another price table is `assaio-agent reprice`, which states the arithmetic with its span and its refusals attached."
	// modelFitUnknownWatchCeiling is the unpriced-token-share threshold above which the
	// premium/cheaper split can no longer be read with confidence -- most of the window
	// is invisible to pricing, so a favorable read would be unearned.
	modelFitUnknownWatchCeiling = 0.5
)

func init() { Register(modelFitValidator{}) }

// modelFitValidator reads whether spend concentrates on premium-priced models or spreads
// to cheaper ones (see modelTier), and contrasts AI-line output per token between tiers.
//
// It figures no saving. A saving is a claim about an alternative history, and this binary
// refuses one in as many words: internal/reprice states what a window *cost* against another
// table and never what would have been kept. Re-pricing the premium bundle onto the cheapest
// tier in use is that same arithmetic, and it belongs there whole -- with the span it projects
// over, the cache mix it carries forward and the unpriced margin it leaves -- rather than here
// as a monthly figure carrying none of them.
type modelFitValidator struct{}

func (modelFitValidator) Name() string       { return modelFitName }
func (modelFitValidator) Title() string      { return modelFitTitle }
func (modelFitValidator) Describe() string   { return modelFitDescribe }
func (modelFitValidator) Layer() layer.Layer { return layer.Activity } // the premium-model token share; the lines-per-token note is context, not the claim

//nolint:gocritic // Input is a small value bundle required by the Validator interface; analyzed once per CLI run, not a hot path.
func (modelFitValidator) Analyze(in Input) Result {
	r := Result{Name: modelFitName, Title: modelFitTitle, Describe: modelFitDescribe, HowToRead: modelFitHowToRead}
	if len(in.Usage) == 0 {
		r.noData("active days", "No usage in this window.")
		return r
	}
	r.restsOn(tokenDays(&in))
	tiers := modelTierTotals(in.ByModel)

	total := tiers.premium + tiers.cheaper + tiers.other
	known := tiers.premium + tiers.cheaper
	unpriceable := fracOf(tiers.other, total) > modelFitUnknownWatchCeiling

	var premiumShare float64
	if known > 0 {
		premiumShare = float64(tiers.premium) / float64(known)
	}

	r.Read = modelFitRead(unpriceable, known > 0)
	r.Purity = neutralPurity
	// Both shares divide by the tokens that carry a tier, which is what the takeaway says and
	// what the split is a split *of*. Dividing by the window's whole token count instead put a
	// third quantity in the denominator and made the two figures disagree with the sentence
	// under them by exactly the unpriced share.
	r.Figures = []Figure{
		{Label: premiumTierLabel(), Value: humanize.PercentOrDash(tiers.premium, known, 1), Note: tierLineRate(&tiers.premiumLines)},
		{Label: cheaperTierLabel(), Value: humanize.PercentOrDash(tiers.cheaper, known, 1), Note: tierLineRate(&tiers.cheaperLines)},
	}
	if tiers.other > 0 {
		r.Figures = append(r.Figures, Figure{
			Label: "unpriced (unknown model)", Value: humanize.PercentOrDash(tiers.other, total, 1),
			Note: "of the whole window, and outside the denominator of the two shares above",
		})
	}
	r.Figures = append(r.Figures, Figure{
		Label: "sub-agent delegation", Value: humanize.PercentOrDash(in.Delegation.Sub, in.Delegation.Total, 1), Note: "of tokens run inside Task sub-agents",
	})
	r.Bars = modelBars(in.ByModel)
	if unpriceable {
		r.Caveats = []string{"Most tokens this window ran on a model absent from the price table -- the premium/cheaper split above is not a confident read."}
	}
	if !unpriceable && known > 0 {
		r.Caveats = append(r.Caveats, unsourcedLine("a premium-token share", ownHistoryWouldSettleIt))
	}
	if left := known - tiers.premiumLines.OwnTokens() - tiers.cheaperLines.OwnTokens(); left > 0 {
		r.Caveats = append(r.Caveats, "Lines per 1M tokens count only usage whose source records lines for the model that ran. This leaves out "+
			humanize.PercentOrDash(left, known, 0)+" of tiered tokens from sources that record no lines or "+report.SharedUsage+".")
	}
	r.Caveats = append(r.Caveats, uncountedCaveats(tokensByTool(in.Usage))...)
	r.Takeaway = modelFitTakeaway(unpriceable, known > 0, premiumShare)
	return r
}

// modelFitRead keeps the one judgement this metric can defend and drops the one it cannot.
// Too much of the window on models the price table does not know is a statement about the
// evidence, so it stays a withheld read; the premium/cheaper mix itself is reported and not
// graded, since the 80% ceiling that used to flag it was a number picked once (B177) and
// running everything on the strong model is a choice, not a defect.
func modelFitRead(unpriceable, known bool) Read {
	if unpriceable || !known {
		return noDataRead
	}
	return reportedRead
}

func modelFitTakeaway(unpriceable, known bool, premiumShare float64) string {
	switch {
	case unpriceable:
		return "Most spend this window is on a model with no known price -- add it to the price table before trusting this read."
	case !known:
		return "No token in this window ran on a model the price table places in a tier, so there is no premium/cheaper split to read."
	default:
		return humanize.Percent(premiumShare) + " of the tokens that carry a tier ran on a premium model. " +
			"Routine edits and boilerplate are often just as good on cheaper models, which is where a mix like this gets trimmed -- but running everything on the strong model is a choice, and nothing published says at what share it becomes the wrong one."
	}
}

// tierTotals is the window's tokens per tier and, per priced tier, the population its lines per
// token divide: usage whose lines are the lines of the model that ran.
type tierTotals struct {
	premium, cheaper, other    int64
	premiumLines, cheaperLines report.LineRateBasis
}

// modelTierTotals sums each ModelStat into its tier -- isolated from Result-building so the tier
// accounting itself is directly unit-testable.
func modelTierTotals(models []ModelStat) tierTotals {
	var t tierTotals
	for i := range models {
		m := &models[i]
		switch m.Tier {
		case tierPremium:
			t.premium += m.Tokens
			t.premiumLines.Merge(&m.LineRate)
		case tierCheaper:
			t.cheaper += m.Tokens
			t.cheaperLines.Merge(&m.LineRate)
		default:
			t.other += m.Tokens
		}
	}
	return t
}

// tierLineRate is one tier's figure note: lines per 1M tokens over the usage whose lines are its
// own model's.
func tierLineRate(b *report.LineRateBasis) string {
	return linesPerMTok(b.OwnLines(), b.OwnTokens()) + " lines/1M tok"
}

// premiumTierLabel and cheaperTierLabel document the live price threshold in the label
// itself, so the text stays accurate if premiumOutputPriceFloor ever changes.
func premiumTierLabel() string {
	return fmt.Sprintf("premium (>=$%.0f/1M out)", premiumOutputPriceFloor*1e6)
}

func cheaperTierLabel() string {
	return fmt.Sprintf("cheaper (<$%.0f/1M out)", premiumOutputPriceFloor*1e6)
}

// modelBars ranks models by token usage descending, for the dashboard's model-split
// visualization. No re-sort needed here: BuildInput already sorts ByModel by Tokens desc.
// It is nil when no source behind the window counts tokens: models ran, so an empty ranking
// would deny usage that was only never measured.
func modelBars(models []ModelStat) []Bar {
	var maxTokens int64
	if len(models) > 0 {
		maxTokens = models[0].Tokens
	}
	var bars []Bar
	for i := range models {
		m := &models[i]
		if !m.Tokened {
			continue
		}
		bars = append(bars, Bar{Label: groupLabel(m.Model), Value: humanize.Count(m.Tokens) + " tokens", Frac: fracOf(m.Tokens, maxTokens)})
	}
	return bars
}

// linesPerMTok renders AI lines per 1M tokens, "—" when tokens is zero.
// linesPerMTokFloor is the token base below which the rate is an artifact of its denominator
// rather than a property of the model. A tier that ran a few thousand tokens and happened to
// catch a whole session's line credit reads in the millions of lines per million tokens, beside
// a real figure in the hundreds -- an 830x contrast off 3.5K tokens on the maintainer's own
// store, printed directly under a how-to-read suggesting the cheaper model is the bargain.
const linesPerMTokFloor = 100_000

func linesPerMTok(lines, tokens int64) string {
	if tokens == 0 {
		return "—"
	}
	if tokens < linesPerMTokFloor {
		return "—"
	}
	return strconv.FormatFloat(float64(lines)*1_000_000/float64(tokens), 'f', 1, 64)
}
