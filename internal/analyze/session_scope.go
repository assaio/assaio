package analyze

import (
	"slices"

	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/trace"
)

// SessionScope is the one population of a window's sessions that session figures are read over,
// and what the rest are. A one-shot SDK call and a terminal session share no rate: a script's
// call has no second turn and no edit by design, so a share over both measures how often the
// script ran.
//
// Populations are never blended. While the window holds a terminal session, only terminal
// sessions are counted. A window with none is read over the sessions with no start this
// build could read, because leaving those out would report a tool that was used as one that was not.
type SessionScope struct {
	// Counted are the sessions every session figure is read over; empty when the window holds
	// neither a terminal session nor one with no start this build could read.
	Counted []store.SessionRow
	// Scripted, Unrecognized, Mixed and Startless are the sessions left out, by reason: started
	// by a script or an SDK caller, by a start this build does not know, under more than one
	// start, and with none this build could read. Startless is 0 when those are the ones counted.
	Scripted, Unrecognized, Mixed, Startless int
	// UnrecognizedStarts are the distinct starts behind Unrecognized, sorted, as the source wrote
	// them. A start is free text on some sources, so no public artifact may print one.
	UnrecognizedStarts []string

	terminal bool
}

// ScopeSessions picks the population of sessions a session figure may be read over.
func ScopeSessions(sessions []store.SessionRow) SessionScope {
	var s SessionScope
	var terminal, startless []store.SessionRow
	for i := range sessions {
		switch trace.StartClass(&sessions[i]) {
		case trace.StartMixed:
			s.Mixed++
		case trace.Startless:
			startless = append(startless, sessions[i])
		case trace.StartTerminal:
			terminal = append(terminal, sessions[i])
		case trace.StartScripted:
			s.Scripted++
		default:
			s.Unrecognized++
			if !slices.Contains(s.UnrecognizedStarts, sessions[i].Entrypoint) {
				s.UnrecognizedStarts = append(s.UnrecognizedStarts, sessions[i].Entrypoint)
			}
		}
	}
	slices.Sort(s.UnrecognizedStarts)
	if len(terminal) > 0 {
		s.terminal, s.Counted, s.Startless = true, terminal, len(startless)
		return s
	}
	s.Counted = startless
	return s
}

// startScope classifies an entrypoint by the rule the trace detectors use, so a session counts
// as a terminal one here exactly when its main loop does there.
func startScope(entrypoint string) string {
	return trace.Scope(&store.Timeline{Entrypoint: entrypoint})
}

// Terminal reports whether the counted sessions are recorded as run from a terminal. False with
// sessions counted means none is, and the counted ones have no start this build could read.
func (s *SessionScope) Terminal() bool { return s.terminal }

// Excluded is how many of the window's sessions the figures leave out.
func (s *SessionScope) Excluded() int { return s.Scripted + s.Unrecognized + s.Mixed + s.Startless }

// Total is every session in the window, counted or not.
func (s *SessionScope) Total() int { return len(s.Counted) + s.Excluded() }

// answering narrows the counted sessions to those whose source records every id, with the share
// of all the window's sessions they are.
func (s *SessionScope) answering(ids ...string) (kept []store.SessionRow, share float64) {
	kept = sessionsAnswering(s.Counted, ids...)
	return kept, shareOf(int64(len(kept)), int64(s.Total()))
}

// canRecord reports whether any session of the window, in scope or not, comes from a source that
// records every id.
func canRecord(all []store.SessionRow, ids ...string) bool {
	return len(sessionsAnswering(all, ids...)) > 0
}
