package report

import "sort"

// MoverRow is one group's change in cost and AI lines between two adjacent equal windows. A
// delta is nil unless both windows measured the thing: a change whose one side is an absence is
// not a change.
type MoverRow struct {
	Group      string
	Now, Prior MoverSide
	DeltaCost  *float64
	DeltaLines *int64
}

// MoverSide is one window's half of a MoverRow. Cost is nil when nothing in the group priced and
// Lines when no source in it records a changed line. HasUnpriced marks a cost that leaves some
// usage out, so it and the delta are floors and carry a "*".
type MoverSide struct {
	Cost        *float64
	Lines       *int64
	HasUnpriced bool
	Untokened   bool
	// The unpriced condition is kept per window, never pooled. Every marked figure -- "COST $
	// NOW" and the delta it feeds -- is anchored on one of the two, so a share over their sum
	// would legend a column with an error bar computed from rows outside it.
	UnpricedTokens, Tokens int64
}

// Movers diffs two windows' per-group effectiveness rows into MoverRows, sorted by the
// magnitude of the cost change (largest movers first) so "what changed" leads. A group with no
// usage in one window compares against zero, surfacing new and dropped work. span says whether
// the store reaches back over the prior window for the sources a group holds; where it does not, no
// base and no delta is kept.
func Movers(recent, prior []EffRow, span PriorSpan) []MoverRow {
	byGroup := map[string]*MoverRow{}
	at := func(g string) *MoverRow {
		if _, ok := byGroup[g]; !ok {
			byGroup[g] = &MoverRow{Group: g}
		}
		return byGroup[g]
	}
	inRecent, inPrior := map[string]bool{}, map[string]bool{}
	for i := range recent {
		at(recent[i].Group).Now = moverSide(&recent[i])
		inRecent[recent[i].Group] = true
	}
	for i := range prior {
		at(prior[i].Group).Prior = moverSide(&prior[i])
		inPrior[prior[i].Group] = true
	}
	out := make([]MoverRow, 0, len(byGroup))
	for g, m := range byGroup {
		if !inRecent[g] {
			m.Now = idleBeside(&m.Prior)
		}
		if !inPrior[g] {
			m.Prior = idleBeside(&m.Now)
		}
		if span.HeldFor(g) {
			m.DeltaCost = difference(m.Now.Cost, m.Prior.Cost)
			m.DeltaLines = difference(m.Now.Lines, m.Prior.Lines)
		} else {
			m.Prior = MoverSide{}
		}
		out = append(out, *m)
	}
	sortMovers(out)
	return out
}

func moverSide(e *EffRow) MoverSide {
	s := MoverSide{
		Cost: e.Cost, HasUnpriced: e.HasUnpriced, Untokened: e.HasUnpriced && !e.Tokened,
		UnpricedTokens: e.UnpricedTokens, Tokens: e.TokensTotal,
	}
	if e.LineCapable {
		s.Lines = &e.LinesAdded
	}
	return s
}

// idleBeside is the side of a window in which a group had no usage: zero of whatever the other
// window measured, and still nothing for what the group's own sources never record.
func idleBeside(other *MoverSide) MoverSide {
	var s MoverSide
	if other.Cost != nil {
		s.Cost = new(float64)
	}
	if other.Lines != nil {
		s.Lines = new(int64)
	}
	return s
}

func difference[T int64 | float64](now, prior *T) *T {
	if now == nil || prior == nil {
		return nil
	}
	d := *now - *prior
	return &d
}

// sortMovers puts measured cost changes first, largest leading, then the groups with no
// measurable change by what they cost now. The name breaks ties so the order is diffable.
func sortMovers(rows []MoverRow) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := &rows[i], &rows[j]
		if da, db := magnitude(a.DeltaCost), magnitude(b.DeltaCost); da != db {
			return da > db
		}
		if a.DeltaCost == nil {
			if ca, cb := costValue(a.Now.Cost), costValue(b.Now.Cost); ca != cb {
				return ca > cb
			}
		}
		return a.Group < b.Group
	})
}

// magnitude is |d|, and below every real change when there is none to measure.
func magnitude(d *float64) float64 {
	if d == nil {
		return -1
	}
	if *d < 0 {
		return -*d
	}
	return *d
}
