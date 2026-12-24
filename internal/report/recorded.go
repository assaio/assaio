package report

import (
	"strconv"

	"github.com/assaio/assaio/internal/humanize"
	"github.com/assaio/assaio/internal/parser"
)

// recordedCount is n where tool keeps the counter behind signal id, and nil where it does not.
// A non-zero n is its own evidence that something counted it: an exec plugin may state a counter
// its declared floor does not promise, and that figure is part of the row's cost.
func recordedCount(tool, id string, n int64) *int64 {
	if n == 0 && !parser.Answers(tool, id) {
		return nil
	}
	return &n
}

// addRecorded sums two counters, treating nil as a source with nothing to add. The sum is nil
// only when neither side was recorded, and never aliases either argument.
func addRecorded(a, b *int64) *int64 {
	if a == nil && b == nil {
		return nil
	}
	var sum int64
	for _, n := range []*int64{a, b} {
		if n != nil {
			sum += *n
		}
	}
	return &sum
}

// recordedCell renders a counter for a table, "—" when nothing recorded it.
func recordedCell(n *int64) string {
	if n == nil {
		return "—"
	}
	return humanize.Int(*n)
}

// recordedCSV renders a counter for a CSV cell, empty when nothing recorded it.
func recordedCSV(n *int64) string {
	if n == nil {
		return ""
	}
	return strconv.FormatInt(*n, 10)
}
