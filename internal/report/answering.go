package report

import (
	"slices"

	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/store"
)

// The capability filter, in one place for both row shapes. A figure averaged over a source
// that never records the thing reads that silence as a zero, which is the one mistake a
// summary can make that nobody can see afterwards (ADR 0011). Exported because the
// validators ask the same question, and two copies of this loop would be two answers to it.

// SessionsAnswering keeps the sessions whose source can answer signal id.
func SessionsAnswering(rows []store.SessionRow, id string) []store.SessionRow {
	out := make([]store.SessionRow, 0, len(rows))
	for i := range rows {
		if parser.Answers(rows[i].Tool, id) {
			out = append(out, rows[i])
		}
	}
	return out
}

// UsageAnswering keeps the usage rows whose source can answer signal id. A rate over a
// stored column needs this as much as a session figure does: a source recording changed
// lines but no rework contributes its lines to the denominator and a structural zero to
// the numerator, which lowers the rate with work nobody measured.
func UsageAnswering(rows []store.UsageRow, id string) []store.UsageRow {
	out := make([]store.UsageRow, 0, len(rows))
	for i := range rows {
		if parser.Answers(rows[i].Tool, id) {
			out = append(out, rows[i])
		}
	}
	return out
}

// AnySourceAnswers reports whether any row came from a source that can answer signal id. It is
// the predicate a whole-window figure needs, where UsageAnswering gives the subset a rate needs.
func AnySourceAnswers(rows []store.UsageRow, id string) bool {
	for i := range rows {
		if parser.Answers(rows[i].Tool, id) {
			return true
		}
	}
	return false
}

// RowTokens is a row's billable token total. Reasoning is a subset of output
// (usage.Record) and is never re-added, which is the reason this lives in one place: a
// second copy of the sum is a second answer to what a window cost.
func RowTokens(r *store.UsageRow) int64 {
	return r.In + r.Out + r.CacheRead + r.CacheWrite
}

// CountsTokens reports whether tokens is a measurement of tool's usage: the tool publishes a
// token counter, or the total is its own evidence that something counted it. The second half is
// what keeps a row from a source this build does not know, synced or stored by a newer one.
func CountsTokens(tool string, tokens int64) bool {
	return tokens > 0 || parser.Answers(tool, parser.SignalTokensTotal)
}

// CountedUsage keeps the rows whose tokens something counted (CountsTokens).
func CountedUsage(rows []store.UsageRow) []store.UsageRow {
	var kept []store.UsageRow
	for i := range rows {
		if CountsTokens(rows[i].Tool, RowTokens(&rows[i])) {
			kept = append(kept, rows[i])
		}
	}
	return kept
}

// AnyCounted reports whether something counted the tokens of any row (CountsTokens).
func AnyCounted(rows []store.UsageRow) bool {
	return slices.ContainsFunc(rows, func(r store.UsageRow) bool { return CountsTokens(r.Tool, RowTokens(&r)) })
}

// TokensIn totals RowTokens across rows, so a caller can state a subset's reach as a share
// of the window.
func TokensIn(rows []store.UsageRow) int64 {
	var sum int64
	for i := range rows {
		sum += RowTokens(&rows[i])
	}
	return sum
}
