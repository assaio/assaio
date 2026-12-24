package share

import "fmt"

// archetypeCount is the closed size of the set. It is on the card ("06 of 12") because a
// set with a stated size is a collection, and a collection invites the next person to
// find theirs -- which an open-ended label never does.
const archetypeCount = 12

// kind is one archetype: a shape of working, never a rank. fires reads the same shares
// every other surface reads, and the first that matches in this order wins, so two people
// with the same window always get the same name.
type kind struct {
	name   string
	flavor func(f *facts) string
	fires  func(f *facts) bool
}

// kinds is ordered from most specific to least. The last entry has no condition, so the
// classification is total: there is no window that comes back without an archetype.
var kinds = []kind{
	{
		name: "The Delegator",
		flavor: func(f *facts) string {
			return f.delegation.text() + " of the tokens were used inside sub-agents."
		},
		fires: func(f *facts) bool { return f.delegation.ok && f.delegation.v >= 25 },
	},
	{
		name: "The Conductor",
		flavor: func(f *facts) string {
			return f.conversational.text() + " of " + f.scope.Noun() + " recorded no file edit."
		},
		fires: func(f *facts) bool { return f.conversational.ok && f.conversational.v >= 80 },
	},
	{
		name: "The Operator",
		flavor: func(f *facts) string {
			return "Across all launch methods, " + f.commands.text() + " of the classified tool calls were commands."
		},
		fires: func(f *facts) bool { return f.commands.ok && f.commands.v >= 45 },
	},
	{
		name: "The Off-Hours Shift",
		flavor: func(f *facts) string {
			line := f.offHours.text() + " of " + f.scope.Noun() + " started " + offHoursBand()
			if f.weekend.ok {
				line += ", and " + f.weekend.text() + " on a weekend"
			}
			return line + "."
		},
		fires: func(f *facts) bool { return f.offHours.ok && f.offHours.v >= 60 },
	},
	{
		name: "The Refiner",
		flavor: func(f *facts) string {
			return f.rework.text() + " of AI-written lines were undone in the same session."
		},
		fires: func(f *facts) bool { return f.rework.ok && f.rework.v >= 12 },
	},
	{
		name: "The Cartographer",
		flavor: func(f *facts) string {
			return f.conversational.text() + " of " + f.scope.Noun() + " recorded no file edit. Across all launch methods, commands made up less than 30% of classified tool calls."
		},
		fires: func(f *facts) bool { return f.conversational.ok && f.conversational.v >= 60 && f.commands.or(100) < 30 },
	},
	{
		name: "The Sprinter",
		flavor: func(f *facts) string {
			return sessionCount(f) + " across the window, an average of " + f.sessionsPerDay.text() + " a day on the days they ran."
		},
		fires: func(f *facts) bool { return f.sessionsPerDay.ok && f.sessionsPerDay.v >= 40 },
	},
	{
		name: "The Economist",
		flavor: func(f *facts) string {
			return fmt.Sprintf("Premium-priced models accounted for %s of tokens.", f.premium.text())
		},
		fires: func(f *facts) bool { return f.premium.ok && f.premium.v <= 55 },
	},
	{
		name: "The Marathoner",
		flavor: func(f *facts) string {
			return joined(" ", f.compaction.text()+" of "+f.scope.Noun()+" hit a context compaction.", focusedLine(f))
		},
		fires: func(f *facts) bool { return f.compaction.ok && f.compaction.v >= 10 },
	},
	{
		name: "The Archivist",
		flavor: func(f *facts) string {
			return f.cacheRead.text() + " of input context came from the prompt cache."
		},
		fires: func(f *facts) bool { return f.cacheRead.ok && f.cacheRead.v >= 98 },
	},
	{
		name: "The Newcomer",
		flavor: func(f *facts) string {
			return "Fewer than 25 sessions in this window."
		},
		// Every session, not the ones in scope: this is about how much the window holds, and a
		// window full of scripted runs is not a young one.
		fires: func(f *facts) bool { return f.scope.Total() < 25 },
	},
	{
		name: "The Builder",
		flavor: func(_ *facts) string {
			return "No other archetype matched this window's figures."
		},
		fires: func(_ *facts) bool { return true },
	},
}

// classify names the window's archetype. It always returns one: the final kind fires
// unconditionally, so no card renders a blank where an identity should be.
func classify(f *facts) Archetype {
	for i := range kinds {
		if kinds[i].fires(f) {
			return Archetype{Name: kinds[i].name, Flavor: kinds[i].flavor(f), Index: i + 1, Of: archetypeCount}
		}
	}
	last := len(kinds) - 1
	return Archetype{Name: kinds[last].name, Flavor: kinds[last].flavor(f), Index: len(kinds), Of: archetypeCount}
}
