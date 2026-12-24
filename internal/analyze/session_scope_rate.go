package analyze

import (
	"time"

	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/trace"
)

const dayLayout = "2006-01-02"

// counts reports whether a usage row belongs to the counted sessions, by the same rule.
func (s *SessionScope) counts(row *store.UsageRow) bool {
	if s.terminal {
		return startScope(row.Entrypoint) == trace.Interactive
	}
	return row.Entrypoint == ""
}

// sessionsPerActiveDay divides the counted sessions by the days they ran on. Both sides carry
// the scope: a day on which only a script ran is not a day without a terminal session.
func (s *SessionScope) sessionsPerActiveDay(usage []store.UsageRow) Figure {
	f := Figure{Label: "sessions/active-day", Value: "—", Note: "no session here is " + s.FromTerminal()}
	if len(s.Counted) == 0 {
		return f
	}
	days := s.ActiveDays(usage)
	if days == 0 {
		f.Note = "no usage day is recorded for the " + s.Noun() + " counted"
		return f
	}
	f.Value = perActiveDay(int64(len(s.Counted)), int64(days))
	f.Note = s.Noun() + " over the days they ran (UTC)"
	if s.Mixed > 0 {
		f.Note += " -- a session recorded under more than one start may add a day to the divisor"
	}
	return f
}

// sourceDay is one UTC day of one source's usage, kept apart by member on a pooled store.
type sourceDay struct{ tool, member, day string }

// ActiveDays is how many UTC days the counted sessions ran on. A session's first and last day
// are its own; a day between them counts only when usage of the same start was recorded on it,
// since a resumed session may have been idle. Usage names no session, so a day outside every
// counted session's span belongs to a session that is not counted. 0 when no usage is recorded
// for the counted sessions at all.
func (s *SessionScope) ActiveDays(usage []store.UsageRow) int {
	days, between := map[string]struct{}{}, map[sourceDay]struct{}{}
	for i := range s.Counted {
		row := &s.Counted[i]
		if row.FirstTs.IsZero() {
			continue
		}
		first, last := day(row.FirstTs), day(row.LastTs)
		days[first.Format(dayLayout)] = struct{}{}
		if !last.After(first) {
			continue
		}
		days[last.Format(dayLayout)] = struct{}{}
		for d := first.Add(24 * time.Hour); d.Before(last); d = d.Add(24 * time.Hour) {
			between[sourceDay{row.Tool, row.Member, d.Format(dayLayout)}] = struct{}{}
		}
	}
	recorded := false
	for i := range usage {
		row := &usage[i]
		if !s.counts(row) {
			continue
		}
		recorded = true
		if _, ok := between[sourceDay{row.Tool, row.Member, row.Day}]; ok {
			days[row.Day] = struct{}{}
		}
	}
	if !recorded {
		return 0
	}
	return len(days)
}
