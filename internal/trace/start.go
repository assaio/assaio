package trace

import "github.com/assaio/assaio/internal/store"

// The closed vocabulary of how a session was started. A session is classified by the rule Scope
// applies to its main loop, so a session is a terminal one here exactly when its sequence is
// Interactive there.
const (
	// StartTerminal is a session run from a terminal.
	StartTerminal = "terminal"
	// StartScripted is one a script or an SDK caller started.
	StartScripted = "scripted"
	// StartUnrecognized is one whose source records a start this build does not know.
	StartUnrecognized = "unrecognized"
	// StartMixed is one whose records name more than one start.
	StartMixed = "mixed"
	// Startless is one whose source recorded no start, so a scripted run cannot be told apart.
	Startless = "startless"
)

// StartClass classifies one session.
func StartClass(r *store.SessionRow) string {
	switch {
	case r.MixedEntrypoints:
		return StartMixed
	case r.Entrypoint == "":
		return Startless
	}
	switch Scope(&store.Timeline{Entrypoint: r.Entrypoint}) {
	case Interactive:
		return StartTerminal
	case Programmatic:
		return StartScripted
	default:
		return StartUnrecognized
	}
}
