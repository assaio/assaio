package analyze

import (
	"strconv"

	"github.com/assaio/assaio/internal/humanize"
)

// modelBars ranks models by token usage descending, for the dashboard's model-split
// visualization. No re-sort needed here: BuildInput already sorts ByModel by Tokens desc.
// A model that carried no tokens gets no bar: no source counted it, or the id is one no model ran
// under ("<synthetic>", which Claude Code puts on turns it generates locally).
func modelBars(models []ModelStat) []Bar {
	var maxTokens int64
	if len(models) > 0 {
		maxTokens = models[0].Tokens
	}
	var bars []Bar
	for i := range models {
		m := &models[i]
		if m.Tokens == 0 {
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
