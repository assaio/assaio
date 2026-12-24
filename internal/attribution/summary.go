package attribution

import "github.com/assaio/assaio/internal/layer"

// Summarize counts outcomes and names how much of the population had any candidate at all.
func Summarize(results []Result) Summary {
	summary := Summary{Layer: layer.Output, Population: len(results)}
	for i := range results {
		summary.StartClasses.add(results[i].Session.Start)
		switch results[i].Status {
		case statusMatched:
			summary.Matched++
		case statusAmbiguous:
			summary.Ambiguous++
		default:
			summary.Unmatched++
		}
	}
	summary.CandidateCovered = summary.Matched + summary.Ambiguous
	if summary.Population > 0 {
		candidate := float64(summary.CandidateCovered) / float64(summary.Population)
		resolved := float64(summary.Matched) / float64(summary.Population)
		summary.CandidateCoverage, summary.ResolvedCoverage = &candidate, &resolved
	}
	return summary
}
