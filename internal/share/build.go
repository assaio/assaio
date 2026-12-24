package share

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/assaio/assaio/internal/analyze"
	"github.com/assaio/assaio/internal/humanize"
)

// Build shapes one window into the card, the reel and the post beside them. results is
// the same analyze output the text report and the dashboard render, and every figure here
// is read from it or from the prepared aggregates those validators read. The one exception is
// per 100 lines, divided over the line-rate basis `status` builds from the same usage rows.
// basis.Sample marks a run on bundled demo usage, which the first frame then says out loud.
//
//nolint:gocritic // Input is the value bundle the validator framework threads everywhere; taking it the same way keeps this one more reader of it.
func Build(in analyze.Input, results []analyze.Result, window string, basis Basis) Assay {
	v := index(results)
	f := gather(&in, v)
	f.perHundred = perHundred(&f)

	a := Assay{
		Window:    window,
		Days:      f.activeDays,
		Layer:     windowLayer,
		Hook:      pick(&f, basis.Sample),
		Scale:     scaleStats(&f, v),
		Models:    modelSlices(in.ByModel),
		Tools:     toolSlices(in.Usage),
		Archetype: classify(&f),
		Rays:      fingerprint(&f.scope, in.ByModel),
		Profile:   buildProfile(&f),
		Ledger:    ledgerStats(&f),
		Trend:     buildTrend(&in, v, basis),
		Fine:      fine(&f, v, basis.Sample),
		Limit:     limitLine(&f, basis.Sample),
		Hashtag:   Hashtag,
		Install:   InstallCommand,
		ShareCmd:  ShareCommand,
	}
	a.Post = post(&a, &f)
	nonNil(&a)
	return a
}

// nonNil replaces every nil slice with an empty one. A nil slice marshals to `null`, and the
// preview page walks all four without a guard -- one `null` threw inside the draw loop and
// left the canvas frozen on its background, which is the state "Save the reel" would then
// have recorded. A window with nothing in it must render as an empty card, not a dead one.
func nonNil(a *Assay) {
	if a.Models == nil {
		a.Models = []Slice{}
	}
	if a.Tools == nil {
		a.Tools = []Slice{}
	}
	if a.Rays.Rays == nil {
		a.Rays.Rays = []Ray{}
	}
	if a.Profile.Axes == nil {
		a.Profile.Axes = []Axis{}
	}
	if a.Ledger == nil {
		a.Ledger = []Stat{}
	}
	if a.Scale == nil {
		a.Scale = []Stat{}
	}
	if a.Profile.Caveats == nil {
		a.Profile.Caveats = []string{}
	}
	if a.Fine == nil {
		a.Fine = []string{}
	}
}

// limitLine is the short form of Fine, for the artifact rather than the page. It names the
// layer and the sessions the session figures cover, marks an estimate as an estimate, and says
// sample data is sample data -- the things a reader of a shared image cannot check for themselves.
func limitLine(f *facts, sample bool) string {
	parts := []string{windowLayer + " layer"}
	if s := scopeLimit(f); s != "" {
		parts = append(parts, s)
	}
	if f.cost != nil {
		if f.costIsComplete() {
			parts = append(parts, "$ estimated at public API prices, not a bill")
		} else {
			parts = append(parts, "$ is a floor: "+f.pricedCoverage+" of usage is priced")
		}
	}
	parts = append(parts, "no repository named")
	line := strings.Join(parts, " · ")
	if sample {
		return "SAMPLE DATA · " + line
	}
	return line
}

func scaleStats(f *facts, v verdicts) []Stat {
	tokens := Stat{Label: "tokens", Value: "—", Note: "no source here counts them"}
	if f.tokensOK {
		tokens = Stat{Label: "tokens", Value: humanize.Count(f.tokens)}
	}
	out := []Stat{
		tokens,
		{Label: f.scope.Noun(), Value: scopedCount(f)},
		{Label: "active days", Value: strconv.FormatInt(f.activeDays, 10)},
		{Label: "models · tools", Value: fmt.Sprintf("%d · %d", f.models, f.tools)},
	}
	if s := v.value("adoption", "projects"); s != "" {
		// A count, never a name: the redaction rule allows how many repositories, never which.
		out = append(out, Stat{Label: "repositories", Value: s, Note: "never named"})
	}
	return out
}

// withTokens drops models that carried none. It exists for "<synthetic>", Claude Code's
// marker for its own locally-generated turns: it has no tokens by construction, so publishing
// it spends a palette slot on a labelled 0.0% band and counts a model nobody ran.
func withTokens(byModel []analyze.ModelStat) []analyze.ModelStat {
	out := make([]analyze.ModelStat, 0, len(byModel))
	for i := range byModel {
		if byModel[i].Tokens > 0 {
			out = append(out, byModel[i])
		}
	}
	return out
}

func modelSlices(byModel []analyze.ModelStat) []Slice {
	byModel = withTokens(byModel)
	var total int64
	for i := range byModel {
		total += byModel[i].Tokens
	}
	if total == 0 {
		return nil
	}
	palette := hues(byModel)
	var out []Slice
	var rest int64
	for i := range byModel {
		m := &byModel[i]
		if i >= 4 {
			rest += m.Tokens
			continue
		}
		out = append(out, Slice{
			Label: m.Model,
			Value: humanize.PercentAt(float64(m.Tokens)/float64(total), 1),
			Frac:  float64(m.Tokens) / float64(total),
			Hue:   palette[m.Model],
		})
	}
	if rest > 0 {
		out = append(out, Slice{
			Label: fmt.Sprintf("+ %d more", len(byModel)-4),
			Value: humanize.PercentAt(float64(rest)/float64(total), 1),
			Frac:  float64(rest) / float64(total),
			Hue:   4,
		})
	}
	return out
}
