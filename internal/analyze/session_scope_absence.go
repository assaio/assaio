package analyze

import (
	"github.com/assaio/assaio/internal/humanize"
	"github.com/assaio/assaio/internal/store"
)

// nothingCounted says why the scope is empty in a window that holds sessions.
func (s *SessionScope) nothingCounted(cannot string) string {
	out := "No session here is " + s.FromTerminal() + ", and all have a recorded start. None count, so " + cannot + "."
	if s.Unrecognized > 0 {
		out += " This omits " + humanize.Int(int64(s.Unrecognized)) + " " + s.otherStart(true) + "."
	}
	return out
}

// nothingAnswers says why no counted session could be read: no source in the window records the
// thing at all, the scope is empty, or the sessions that do record it are outside the scope.
func (s *SessionScope) nothingAnswers(all []store.SessionRow, records, cannot string, ids ...string) string {
	switch {
	case !canRecord(all, ids...):
		return "No source in this window " + records + ", so " + cannot + "."
	case len(s.Counted) == 0:
		return s.nothingCounted(cannot)
	default:
		return "No session " + s.population() + " comes from a source that " + records + ", so " + cannot + "."
	}
}

// basisFigure is f when some counted session could produce it, and otherwise "—" with the reason:
// the same three nothingAnswers tells apart. what names the thing not recorded.
func (s *SessionScope) basisFigure(all []store.SessionRow, f Figure, what string, basis int, ids ...string) Figure {
	if basis > 0 {
		return f
	}
	absent := Figure{Label: f.Label, Value: "—"}
	switch {
	case !canRecord(all, ids...):
		absent.Note = "no source here records " + what
	case len(s.Counted) == 0:
		absent.Note = "none is " + s.FromTerminal()
	default:
		absent.Note = "no session counted here is from a source that records " + what
	}
	return absent
}

// countFigure states how many counted sessions a figure row rests on, and withholds an empty
// scope: sessions outside it are not a window in which nobody ran the tool.
func (s *SessionScope) countFigure(label string, n int) Figure {
	if n == 0 {
		return Figure{Label: label, Value: "—", Note: "none is " + s.FromTerminal()}
	}
	return Figure{Label: label, Value: humanize.Int(int64(n)), Note: s.population()}
}
