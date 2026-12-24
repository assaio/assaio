package analyze

import "github.com/assaio/assaio/internal/store"

// breadth is how far the window's usage has spread over projects. "Broad" rests on the counted
// sessions alone, both for how many there are and for the projects they name: a script's run in a
// second repository is not use that has spread there.
type breadth struct {
	// known is false when no usage row names a project at all.
	known bool
	// usage is the projects of every usage row, counted those of the sessions in scope.
	usage, counted int
	// enough is whether the sessions in scope reach the floor "broad" needs.
	enough bool
	// someUnnamed is whether some usage names no project.
	someUnnamed bool
}

func (b *breadth) broad() bool { return b.known && b.counted > 1 && b.enough }

// sentence says "broad" only of a broad window, and otherwise names what it lacks. A rising trend
// never earns the word: it is a different fact.
func (b *breadth) sentence(s *SessionScope) string {
	switch {
	case !b.known:
		return "No usage row in this window names a project, so breadth cannot be read."
	case b.broad():
		return "Usage is broad across projects."
	case b.usage > 1 && len(s.Counted) == 0:
		return "Usage spans more than one project, but no session here is " + s.FromTerminal() + ", so none count toward breadth."
	case b.usage > 1 && !b.enough:
		return "Usage spans more than one project, but too few " + s.Noun() + " count in this window to call usage broad."
	case b.usage > 1:
		return "Usage spans more than one project, but the " + s.Noun() + " counted here name at most one. Only excluded sessions name other projects."
	case b.someUnnamed:
		return "Some usage names a single project. The rest names no project and may span others."
	default:
		return "All usage is in one project."
	}
}

// projectsCounted is how many distinct projects the usage of the sessions in scope names. It reads
// usage rows and not sessions: a session that worked in two projects names neither on its own row.
func (s *SessionScope) projectsCounted(usage []store.UsageRow) int {
	seen := map[string]struct{}{}
	for i := range usage {
		if usage[i].Project != "" && s.counts(&usage[i]) {
			seen[usage[i].Project] = struct{}{}
		}
	}
	return len(seen)
}
