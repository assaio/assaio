package analyze

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/assaio/assaio/internal/humanize"
	"github.com/assaio/assaio/internal/parser"

	"github.com/assaio/assaio/internal/report"
	"github.com/assaio/assaio/internal/store"
)

// contextFigures renders each figure over the counted sessions that can carry it, and "—" with the
// reason where none can; all is the window's sessions, counted or not. That is the difference this
// validator exists to keep: a session whose context did not overflow, and a tool that never says
// whether one did.
func contextFigures(all []store.SessionRow, stats *report.SessionStats, scope *SessionScope) []Figure {
	codeMedian, codeMedianOK := medianActiveMinutesForCodeSessions(scope.Counted)
	return []Figure{
		scope.countFigure("sessions", stats.Count),
		scope.basisFigure(all, Figure{Label: "median turns", Value: strconv.FormatInt(stats.MedianTurns, 10)},
			"it", stats.Turned, parser.SignalTurnsCount),
		scope.basisFigure(all, Figure{Label: "peak context", Value: humanize.Count(stats.MedianPeakContextTokens) + " tokens"},
			"it", stats.Contexted, parser.SignalTurnsCount, parser.SignalTokensTotal),
		scope.basisFigure(all, activeWorkFigure(stats, codeMedian, codeMedianOK),
			"focused time", stats.Paced, parser.SignalActiveMinutes),
		scope.basisFigure(all, Figure{Label: "compaction rate", Value: humanize.PercentAt(stats.CompactionRate, 0)},
			"it", stats.Compacting, parser.SignalCompactionsCount),
		scope.basisFigure(all, codeSessionsFigure(stats), "edits", stats.Edited, parser.SignalEditsCount),
	}
}

func codeSessionsFigure(stats *report.SessionStats) Figure {
	return Figure{
		Label: "code sessions", Value: humanize.PercentAt(stats.CodeSessionShare, 0),
		Note: humanize.PercentAt(1-stats.CodeSessionShare, 0) + " conversational",
	}
}

// activeWorkFigure reports both the overall median active minutes and, when at least one
// session made an edit, the median for code sessions alone. The overall median is usually
// pulled down near zero by many quick, non-code sessions, so showing it bare, without the
// code-session contrast, misrepresents how long focused work sessions run.
func activeWorkFigure(stats *report.SessionStats, codeMedian float64, codeMedianOK bool) Figure {
	f := Figure{Label: "active work", Value: minutesLabel(stats.MedianActiveMinutes) + " median"}
	if codeMedianOK {
		f.Note = "code sessions: ~" + minutesLabel(codeMedian)
	}
	return f
}

func minutesLabel(m float64) string {
	return strconv.FormatFloat(m, 'f', 0, 64) + " min"
}

// medianActiveMinutesForCodeSessions returns the median ActiveMinutes across sessions with
// at least one edit -- the code-producing subset, isolated from the many quick, non-code
// sessions that pull the overall median down near zero. ok is false when no session made an
// edit.
//
// It reads both capabilities it needs, not one: a source recording no edit would put every
// session in the non-code group, and one recording no focused minutes would contribute a
// structural zero to the median of a figure about how long focused work runs.
func medianActiveMinutesForCodeSessions(sessions []store.SessionRow) (median float64, ok bool) {
	measurable := sessionsAnswering(sessions, parser.SignalEditsCount, parser.SignalActiveMinutes)
	var actives []float64
	for i := range measurable {
		if measurable[i].Edits > 0 {
			actives = append(actives, measurable[i].ActiveMinutes)
		}
	}
	if len(actives) == 0 {
		return 0, false
	}
	sort.Float64s(actives)
	return medianAt50(actives), true
}

// narrowestBasis is the smallest number of sessions any figure above rests on -- what
// decides whether the reach has to be stated at all.
func narrowestBasis(stats *report.SessionStats) int {
	return min(stats.Turned, stats.Paced, stats.Edited, stats.Compacting, stats.Contexted)
}

// contextCoverageCaveat names how much of the window each group of figures rests on, so a
// mix of sources never prints one row of numbers quietly describing different subsets of it.
func contextCoverageCaveat(stats *report.SessionStats) string {
	return fmt.Sprintf(
		"Prov.: Of %d sessions in scope, %d come from sources that record turns, %d from sources that record tokens for peak context, %d from sources that record focused minutes, %d from sources that record edits and %d from sources that mark compactions. Each figure excludes missing sessions instead of counting them as zero.",
		stats.Count, stats.Turned, stats.Contexted, stats.Paced, stats.Edited, stats.Compacting,
	)
}
