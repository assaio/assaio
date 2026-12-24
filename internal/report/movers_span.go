package report

import (
	"slices"
	"strings"
	"time"

	"github.com/assaio/assaio/internal/store"
)

// PriorSpan is the earlier window of a comparison set against what the store holds of it: Starts
// is the window's first day and HistoryStart the store's earliest record, zero when it could not
// be read. A store that begins inside the span held only part of the base, so a rise measured
// from it is the store's age, not a change in usage.
type PriorSpan struct {
	Starts       time.Time
	HistoryStart time.Time
	// late are the sources whose own records start after the span does, by when, and lateGroups
	// the groups holding usage from one. Another source's longer history is no evidence for theirs.
	late       map[string]time.Time
	lateGroups map[string]bool
}

// PerSource narrows the span to each source's own history: starts is every source's earliest
// record, zero when it could not be read, and rows are both windows' usage, grouped on by.
func (p PriorSpan) PerSource(starts map[string]time.Time, rows []store.UsageRow, by string) PriorSpan {
	p.late, p.lateGroups = map[string]time.Time{}, map[string]bool{}
	for i := range rows {
		r := &rows[i]
		if from := starts[r.Tool]; !p.reachedBy(from) {
			p.late[r.Tool] = from
			p.lateGroups[usageDimValue(r, by)] = true
		}
	}
	return p
}

// Held reports whether the store reaches back to the span's first day. It is the whole-day rule
// analyze's trend horizon applies: a later start proves the span short, an earlier one proves
// only that the store reaches that far.
func (p PriorSpan) Held() bool { return p.reachedBy(p.HistoryStart) }

// HeldFor is Held narrowed to one group: false too when any source in it started late.
func (p PriorSpan) HeldFor(group string) bool { return p.Held() && !p.lateGroups[group] }

func (p PriorSpan) reachedBy(start time.Time) bool {
	return !start.IsZero() && dayOf(start) <= dayOf(p.Starts)
}

// Note says why no change is stated, or which groups state none, and is empty when the span is
// held for every group.
func (p PriorSpan) Note() string {
	switch {
	case p.Held():
		return p.lateNote()
	case p.HistoryStart.IsZero():
		return "Changes are withheld. The oldest record's date could not be read, so coverage of the prior window is unknown."
	}
	return "Changes are withheld: this store's history begins " + dayOf(p.HistoryStart) +
		" and the prior window starts " + dayOf(p.Starts) + ", so that window is not fully covered."
}

func (p PriorSpan) lateNote() string {
	if len(p.late) == 0 {
		return ""
	}
	named := make([]string, 0, len(p.late))
	for tool, from := range p.late {
		when := "start unknown"
		if !from.IsZero() {
			when = "from " + dayOf(from)
		}
		named = append(named, tool+" ("+when+")")
	}
	slices.Sort(named)
	return "Changes are withheld (—) for every group with usage from any of the following sources, whose stored history starts on an unknown date or after the prior window's start, " +
		dayOf(p.Starts) + ": " + strings.Join(named, ", ") + "."
}

func dayOf(t time.Time) string { return t.UTC().Format(time.DateOnly) }
