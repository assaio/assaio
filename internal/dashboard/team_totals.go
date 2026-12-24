package dashboard

import (
	"github.com/assaio/assaio/internal/pricing"
	"github.com/assaio/assaio/internal/store"
)

// hasMemberData reports whether any row carries a non-empty Member -- the signal that
// usage came from a central store synced from at least one team member, not a purely
// local install.
func hasMemberData(rows []store.UsageRow) bool {
	for i := range rows {
		if rows[i].Member != "" {
			return true
		}
	}
	return false
}

// memberTotals sums each member's AI lines and (when priced) cost across usageRows.
// unpriced[m] marks a member whose cost excludes at least one unpriced-model row, so
// costDisplay can flag their figure as a floor rather than the full spend.
func memberTotals(rows []store.UsageRow, prices pricing.Table) (lines map[string]int64, cost map[string]float64, hasCost, unpriced map[string]bool) {
	lines = make(map[string]int64)
	cost = make(map[string]float64)
	hasCost = make(map[string]bool)
	unpriced = make(map[string]bool)
	for i := range rows {
		m := rows[i].Member
		lines[m] += rows[i].LinesAdded
		if c, ok := prices.CostTokens(rows[i].Model, pricing.Tokens{In: rows[i].In, Out: rows[i].Out, CacheWrite: rows[i].CacheWrite, CacheRead: rows[i].CacheRead, CacheWrite1h: rows[i].CacheWrite1h}); ok {
			cost[m] += c
			hasCost[m] = true
		} else {
			unpriced[m] = true
		}
	}
	return lines, cost, hasCost, unpriced
}

// memberSessionCounts counts sessions per member and returns the set of members seen.
func memberSessionCounts(rows []store.SessionRow) (counts map[string]int, members map[string]struct{}) {
	counts = make(map[string]int)
	members = make(map[string]struct{})
	for i := range rows {
		m := rows[i].Member
		counts[m]++
		members[m] = struct{}{}
	}
	return counts, members
}
