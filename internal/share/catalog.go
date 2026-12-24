package share

import (
	"fmt"

	"github.com/assaio/assaio/internal/humanize"
)

// rules is the catalog, in the tie-breaking order a dead heat resolves by. Adding one is
// a single entry: the selection below reads this slice and nothing else.
var rules = []rule{
	{
		family: "scale", threshold: 1e9,
		at: func(f *facts) num { return num{v: float64(f.tokens), ok: f.tokens > 0} },
		line: func(f *facts) string {
			return fmt.Sprintf("%s tokens in %d days.", humanize.Count(f.tokens), f.activeDays)
		},
		sub: outputSub,
	},
	{
		family: "scale", threshold: 20, sessions: true,
		at: func(f *facts) num { return f.sessionsPerDay },
		line: func(f *facts) string {
			return sessionCount(f) + ". " + f.sessionsPerDay.text() + " a day, on the days they ran."
		},
		sub: everySessionSub,
	},
	{
		family: "scale", threshold: 50_000,
		at: func(f *facts) num { return num{v: float64(f.lines), ok: f.lines > 0} },
		line: func(f *facts) string {
			return humanize.Int(f.lines) + " lines the AI wrote. In one window."
		},
		sub: moneySub,
	},
	{
		family: "scale", threshold: 20_000,
		at: func(f *facts) num { return num{v: float64(f.toolCalls), ok: f.toolCalls > 0} },
		line: func(f *facts) string {
			return humanize.Int(f.toolCalls) + " tool calls in this window."
		},
		sub: func(f *facts) string {
			if !f.rejections.ok {
				return scaleSub(f)
			}
			return "I declined " + f.rejections.text() + ", among the calls whose source records a refusal."
		},
	},
	{
		family: "counterintuition", threshold: 70, sessions: true,
		at: func(f *facts) num { return f.conversational },
		line: func(f *facts) string {
			return f.conversational.text() + " of my " + f.scope.Noun() + " recorded no file edit."
		},
		sub: everySessionSub,
	},
	{
		family: "counterintuition", threshold: 40,
		at: func(f *facts) num { return f.commands },
		line: func(f *facts) string {
			return f.commands.text() + " of my AI's classified tool calls ran a command rather than wrote code."
		},
		sub: scaleSub,
	},
	{
		family: "counterintuition", threshold: 10,
		at: func(f *facts) num { return f.delegation },
		line: func(f *facts) string {
			return f.delegation.text() + " of my tokens were used inside sub-agents."
		},
		sub: scaleSub,
	},
	{
		family: "counterintuition", threshold: 5,
		at:   func(f *facts) num { return num{v: float64(f.models), ok: f.models > 0} },
		line: func(f *facts) string { return fmt.Sprintf("%d models. %d tools. One window.", f.models, f.tools) },
		sub:  scaleSub,
	},
	{
		family: "money", threshold: 1000,
		at: costNum,
		line: func(f *facts) string {
			return humanize.USDCompact(costOf(f)) + " at public API prices. That was one window."
		},
		sub: moneySub,
	},
	{
		family: "human", threshold: 45, sessions: true,
		at: func(f *facts) num { return f.offHours },
		line: func(f *facts) string {
			return f.offHours.text() + " of my " + f.scope.Noun() + " started " + offHoursBand() + "."
		},
		sub: func(f *facts) string {
			if !f.weekend.ok {
				return everySessionSub(f)
			}
			return f.weekend.text() + " of the same sessions started on a weekend."
		},
	},
	{
		// Starts spread evenly over whole weeks put two sevenths of them on a weekend, which is
		// under this bar. A window that is not whole weeks can hold a larger share of weekend.
		family: "human", threshold: 40, sessions: true,
		at: func(f *facts) num { return f.weekend },
		line: func(f *facts) string {
			return f.weekend.text() + " of my " + f.scope.Noun() + " started on a weekend."
		},
		sub: func(f *facts) string {
			if line := focusedLine(f); line != "" {
				return line
			}
			return everySessionSub(f)
		},
	},
	{
		family: "self-critical", threshold: 3,
		at:   func(f *facts) num { return f.rework },
		line: func(f *facts) string { return "The AI deleted " + f.rework.text() + " of what it wrote." },
		sub:  moneySub,
	},
	{
		family: "self-critical", threshold: 80,
		at: func(f *facts) num { return f.premium },
		line: func(f *facts) string {
			return f.premium.text() + " of my tokens ran on premium models. I know."
		},
		sub: moneySub,
	},
	{
		family: "self-critical", threshold: 100,
		at:   func(f *facts) num { return f.rejections },
		line: func(f *facts) string { return "I said no " + f.rejections.text() + " times." },
		sub:  scaleSub,
	},
	{
		family: "craft", threshold: 95,
		at:   func(f *facts) num { return f.cacheRead },
		line: func(f *facts) string { return f.cacheRead.text() + " of my context came from cache." },
		sub:  scaleSub,
	},
}
