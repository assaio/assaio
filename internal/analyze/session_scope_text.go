package analyze

import (
	"strconv"
	"strings"

	"github.com/assaio/assaio/internal/humanize"
)

// Noun names the counted sessions: "terminal sessions" only while every one is recorded as such.
func (s *SessionScope) Noun() string {
	if s.terminal {
		return "terminal sessions"
	}
	return "sessions"
}

// population completes "sessions ..." with what the counted ones have in common.
func (s *SessionScope) population() string {
	if s.terminal || len(s.Counted) == 0 {
		return s.FromTerminal()
	}
	return "with no start this build could read"
}

// FromTerminal is what a session has to be recorded as to count as a terminal one. Beside a
// session recorded under several starts it says "alone": one of those starts may be a terminal.
func (s *SessionScope) FromTerminal() string {
	if s.Mixed > 0 {
		return "recorded as run from a terminal alone"
	}
	return "recorded as run from a terminal"
}

// LeftOutShare is the published share of the window's sessions the figures leave out, "—" for a
// window with no session.
func (s *SessionScope) LeftOutShare() string {
	return humanize.PercentOrDash(int64(s.Excluded()), int64(s.Total()), 0)
}

// Caveat states the population figure is read over and the one it leaves out, with the count and
// the share of each reason, naming the starts this build does not recognize.
func (s *SessionScope) Caveat(figure string) string { return s.caveat(figure, true) }

// PublicCaveat is Caveat without the recorded start values, for an artifact that is posted.
func (s *SessionScope) PublicCaveat(figure string) string { return s.caveat(figure, false) }

func (s *SessionScope) caveat(figure string, named bool) string {
	out := "Scope of " + figure + ": sessions " + s.population() + " -- "
	if s.Excluded() == 0 {
		out += "all " + humanize.Int(int64(s.Total())) + " in this window."
	} else {
		out += humanize.Int(int64(len(s.Counted))) + " of " + humanize.Int(int64(s.Total())) +
			" in this window. That leaves out " + humanize.Int(int64(s.Excluded())) + " (" + s.LeftOutShare() +
			") -- " + s.reasons(named) + "."
	}
	if !s.terminal && len(s.Counted) > 0 {
		out += " No session in this window is " + s.FromTerminal() + ", and a scripted run among the ones counted cannot be told apart."
	}
	return out
}

func (s *SessionScope) reasons(named bool) string {
	var why []string
	for _, r := range []struct {
		n    int
		what string
	}{
		{s.Scripted, "started by a script or an SDK caller"},
		{s.Unrecognized, s.otherStart(named)},
		{s.Mixed, "recorded under more than one start"},
		{s.Startless, "with no start this build could read"},
	} {
		if r.n > 0 {
			why = append(why, humanize.Int(int64(r.n))+" "+r.what)
		}
	}
	return strings.Join(why, ", ")
}

// maxNamedStarts bounds how many recorded starts one sentence quotes.
const maxNamedStarts = 5

// otherStart describes the sessions whose start this build does not know, and names the values
// their sources recorded. A start is free text on some sources, so only one shaped like an
// identifier is printed as written; the rest are counted.
func (s *SessionScope) otherStart(named bool) string {
	out := "with a start this build does not recognize, which may be an editor, a desktop app or a script"
	if !named || len(s.UnrecognizedStarts) == 0 {
		return out
	}
	var quoted []string
	unnamed := 0
	for _, start := range s.UnrecognizedStarts {
		if len(quoted) == maxNamedStarts || !startToken(start) {
			unnamed++
			continue
		}
		quoted = append(quoted, strconv.Quote(start))
	}
	switch {
	case len(quoted) == 0:
		return out + " (recorded under " + humanize.Int(int64(unnamed)) + " distinct value(s) not shown)"
	case unnamed > 0:
		return out + " (recorded as " + strings.Join(quoted, ", ") + " and " + humanize.Int(int64(unnamed)) + " other value(s))"
	}
	return out + " (recorded as " + strings.Join(quoted, ", ") + ")"
}

// startToken reports whether start is a short identifier a tool would write, as opposed to text
// a person or a plugin chose.
func startToken(start string) bool {
	if start == "" || len(start) > 32 {
		return false
	}
	for _, r := range start {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
		default:
			return false
		}
	}
	return true
}
