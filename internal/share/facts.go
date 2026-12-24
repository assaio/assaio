package share

import (
	"time"

	"github.com/assaio/assaio/internal/analyze"
	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/report"
)

// num is a figure that may not exist in this window. The bool is not a nicety: a missing
// off-hours share and an off-hours share of zero are different facts, and a hook that
// fired on the second when it meant the first would publish a lie.
//
// s is the string the validator itself published ("92.6%", ">99%"). Copy renders s and
// never re-formats v, because re-rounding a published 92.6% into "93%" is exactly how a
// shared card starts disagreeing with the report it came from.
type num struct {
	v  float64
	ok bool
	s  string
}

// text is the published form, or "" when this window has no such figure. Empty rather than a
// placeholder: a card is a public artifact, and "? of sessions without an edit" is worse than
// a clause that simply is not there.
func (n num) text() string {
	if n.ok {
		return n.s
	}
	return ""
}

// or is the numeric value, or def when absent. It is for arithmetic and thresholds only;
// anything a reader sees goes through text so the card quotes what analyze published.
func (n num) or(def float64) float64 {
	if n.ok {
		return n.v
	}
	return def
}

// facts is the typed reading of one window. Counts come from the prepared aggregates the
// validators themselves read; shares come from the validator that publishes them, parsed
// from its own published string, so no share here is a second opinion about a number
// analyze already answered.
type facts struct {
	tokens int64
	// tokensOK is false when no source in the window counts tokens, where 0 would be a claim.
	tokensOK bool
	// lines is published only when throughput published it. That validator gates the total on
	// whether any source in the window records a line at all, and says why: summing anyway
	// printed "AI lines total: 0" under an output-layer read, which claims the AI produced
	// nothing rather than that nothing here counts what it produced.
	lines   int64
	linesOK bool
	cost    *float64
	// pricedCoverage is coverage's published, token-weighted share of usage the price table
	// could cost. Totals.Priced is the wrong test: it goes false on a single row of a model
	// with no price even when that model carried no tokens -- the ordinary state, because
	// Claude Code's "<synthetic>" marker is exactly that, and report says so in its own
	// footnote ("they carry no tokens, so the total above is complete"). Reading the boolean
	// printed a floor warning over a complete total.
	pricedCoverage string
	planCost       float64
	// sessions is the count the session shares are read over, never every session of the window;
	// scope says who they are and what is left out.
	sessions   int64
	scope      analyze.SessionScope
	activeDays int64
	models     int
	tools      int
	toolCalls  int64
	rejections num
	historyDay float64

	sessionsPerDay num
	conversational num
	commands       num
	delegation     num
	offHours       num
	weekend        num
	rework         num
	premium        num
	cacheRead      num
	compaction     num

	multiple string
	// belowPlan is the side subscription-fit named, not a threshold re-derived here: the ratio
	// it prints is rounded, and below 1x it has to travel with its direction.
	belowPlan  bool
	apiEquiv   string
	perHundred string
	// lineRate is the population perHundred divides: priced usage from sources that record
	// changed lines, and what it leaves out -- the same basis `status` and `effectiveness` use.
	lineRate   report.LineRateBasis
	focusedP95 string // see focusedLength
}

func gather(in *analyze.Input, v verdicts) facts {
	f := facts{
		tokens:   in.Totals.Tokens,
		tokensOK: report.AnySourceAnswers(in.Usage, parser.SignalTokensTotal),
		cost:     in.Totals.Cost,
		planCost: in.PlanMonthlyCost,
		scope:    analyze.ScopeSessions(in.Sessions),
		models:   countModels(in.ByModel),
	}
	f.sessions = int64(len(f.scope.Counted))
	f.tools = distinctTools(in.Usage)
	f.lineRate = report.BuildInventory(in.Usage, in.Prices).LineRate
	if n, ok := v.count("adoption", "active days"); ok {
		f.activeDays = n
	}
	if n, ok := v.count("throughput", "AI lines total"); ok {
		f.lines, f.linesOK = n, true
	}
	if n, ok := v.count("explore-produce", "classified calls"); ok {
		f.toolCalls = n
	}
	f.rejections = declinedCalls(in.Usage)
	f.historyDay = historyDays(in)

	f.sessionsPerDay = parseNum(v.value("adoption", "sessions/active-day"))
	f.conversational = sessionShare(v, "session-taxonomy", "conversational", f.sessions)
	f.commands = commandShare(in.Usage)
	f.delegation = shareOf(v, "model-fit", "sub-agent delegation")
	if spansAWeek(in) {
		f.offHours = sessionShare(v, "rhythm", "off-hours", f.sessions)
		f.weekend = sessionShare(v, "rhythm", "weekend", f.sessions)
	}
	f.rework = shareOf(v, "rework", "rework")
	f.premium = shareOf(v, "model-fit", "premium (>=$20/1M out)")
	f.cacheRead = shareOf(v, "cache-hygiene", "cache-read share")
	f.compaction = sessionShare(v, "context", "compaction rate", f.sessions)

	f.pricedCoverage = v.value("coverage", "priced coverage")
	f.multiple = v.value("subscription-fit", analyze.UsagePerPlanLabel)
	f.apiEquiv = v.value("subscription-fit", "API-equivalent")
	if r, ok := v["subscription-fit"]; ok {
		f.belowPlan = r.Read.Label == analyze.BelowPlanLabel
	}
	f.focusedP95 = focusedLength(v)
	return f
}

// countModels counts what the card will draw, which is models that carried tokens; see
// withTokens.
func countModels(byModel []analyze.ModelStat) int { return len(withTokens(byModel)) }

func shareOf(v verdicts, validator, label string) num {
	got, ok := v.share(validator, label)
	f, _ := v.figure(validator, label)
	return num{v: got, ok: ok, s: f.Value}
}

// historyDays is how many days of history the store holds behind this window, which is
// what tells a first run from a long-standing one. Zero when the caller could not answer.
func historyDays(in *analyze.Input) float64 {
	if in.HistoryStart.IsZero() || in.Now.IsZero() {
		return 0
	}
	d := in.Now.Sub(in.HistoryStart)
	if d < 0 {
		return 0
	}
	return d.Hours() / 24
}

// costIsComplete is true only when coverage published a full 100%. Anything short of it --
// including ">99%" -- means some usage carried tokens the table could not cost, and the
// figures over it are floors.
func (f *facts) costIsComplete() bool { return f.pricedCoverage == "100%" }

// windowLayer names the layers the card's own figures rest on. Tokens and cost are
// activity; lines are output. Nothing here reaches outcome, and the card says so.
const windowLayer = "activity + output"

// freshWindow is how much history makes a run a first run rather than a habit. Below it
// the universal day-one hook is the honest opening, because a 30-day frame over two days
// of data would name a window the store cannot fill.
const freshWindow = 7 * 24 * time.Hour
