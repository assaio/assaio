package analyze

import (
	"strconv"

	"github.com/assaio/assaio/internal/layer"

	"github.com/assaio/assaio/internal/humanize"
	"github.com/assaio/assaio/internal/report"
)

const (
	adoptionName     = "adoption"
	adoptionTitle    = "Adoption & Usage Breadth"
	adoptionDescribe = "Sessions, active days, and project/tool breadth: how broad AI usage is, and whether it's growing."
	// adoptionHowToRead is Result.HowToRead for this validator -- see its doc comment.
	adoptionHowToRead = "Breadth and growth show how far AI usage has spread across projects, not how good any of it is -- a narrow or flat trend is a cue to invest in onboarding, not a mark against anyone."
	// adoptionBreadthTarget is the project count at which Purity's breadth component
	// saturates to 1.
	adoptionBreadthTarget = 5
	// adoptionMinSessionsForBroad is the minimum count of sessions in scope (SessionScope)
	// that "broad" (more than one project among those sessions) requires before it can carry
	// a favorable Strong read on its own: a script's runs say nothing about how far use has
	// spread, and 2 projects with 1 session each is not yet broad usage, just two data points.
	// Growing is not subject to this floor: a readable trend already carries its own
	// (readTokensTrend's, a nonzero earlier week, both weeks inside the window and the store).
	adoptionMinSessionsForBroad = 3
)

func init() { Register(adoptionValidator{}) }

// adoptionValidator reads how broadly AI tools are used: session volume, active days,
// project/tool breadth, and whether usage is growing or shrinking week over week.
type adoptionValidator struct{}

func (adoptionValidator) Name() string       { return adoptionName }
func (adoptionValidator) Title() string      { return adoptionTitle }
func (adoptionValidator) Describe() string   { return adoptionDescribe }
func (adoptionValidator) Layer() layer.Layer { return layer.Activity } // sessions, active days and breadth

// Trending: the week-over-week figure compares the recent span against the one before it, so the
// history behind that earlier span is part of the claim (analyze.Trending).
func (adoptionValidator) Trending() {}

//nolint:gocritic // Input is a small value bundle required by the Validator interface; analyzed once per CLI run, not a hot path.
func (adoptionValidator) Analyze(in Input) Result {
	r := Result{Name: adoptionName, Title: adoptionTitle, Describe: adoptionDescribe, HowToRead: adoptionHowToRead}
	if len(in.Usage) == 0 && len(in.Sessions) == 0 {
		r.noData("active days", "No usage in this window.")
		return r
	}
	// topN=0: dormant counts must reflect every stale project/tool, never a top-N cap.
	r.restsOn(activeDays(&in), "active days")
	insights := report.BuildInsights(in.Usage, in.Prices, in.Now, in.Recent, 0)
	// Read from tokens, an activity measure: this verdict is about how much the tools are used,
	// and a week that wrote more lines is not thereby a week that used them more.
	tr := readTokensTrend(&in)
	inv := insights.Inventory
	scope := ScopeSessions(in.Sessions)

	// Breadth is a count of projects, and a project comes from a session's working directory.
	// A source that records none -- Antigravity CLI writes no cwd anywhere -- leaves every row
	// unattributed, and "0 projects" then reads as usage that has spread nowhere rather than a
	// breadth nothing measured. The trend half still stands: it sums tokens, not projects.
	breadthKnown := inv.Unattributed < len(in.Usage)
	b := breadth{
		known: breadthKnown, usage: inv.Projects, counted: scope.projectsCounted(in.Usage),
		enough: len(scope.Counted) >= adoptionMinSessionsForBroad, someUnnamed: inv.Unattributed > 0,
	}
	broad := b.broad()

	r.Read = readFor(broad || tr.change() > 0, "Strong")
	r.Purity = adoptionPurity(b.counted, tr.change(), tr.readable(), b.counted > 0)
	// An unread direction is not a flat one, so without breadth to stand on nothing here is a
	// reason to watch.
	if !broad && !tr.readable() {
		r.Read, r.Purity = noDataRead, neutralPurity
	}
	r.Figures = []Figure{
		{Label: "sessions", Value: humanize.Int(int64(len(in.Sessions))), Note: "every session, scripted runs included"},
		{Label: "active days", Value: strconv.Itoa(inv.Days)},
		projectsFigure(inv.Projects, breadthKnown),
		scope.sessionsPerActiveDay(in.Usage),
		dormantFigure(len(insights.GoingStale), len(insights.DormantTools), breadthKnown),
		tr.figure(tokensTrend),
	}
	r.Takeaway = b.sentence(&scope) + " " + adoptionDirection(&tr)
	if len(in.Sessions) > 0 {
		r.Caveats = []string{scope.Caveat("sessions/active-day")}
	}
	return r
}

// dormantFigure counts the projects that have gone quiet, and withholds that half where no row
// names a project at all: "0 dormant" over a window with no projects is a clean bill drawn from
// the same silence the breadth figure withholds on. The unused-tool count beside it is read from
// the tool column and stands either way.
func dormantFigure(stale, unusedTools int, breadthKnown bool) Figure {
	f := Figure{Label: "dormant projects", Value: "—", Note: strconv.Itoa(unusedTools) + " tools unused"}
	if breadthKnown {
		f.Value = strconv.Itoa(stale)
	}
	return f
}

// projectsFigure prints "—" where no row in the window names a project at all. Zero projects
// and a window whose source cannot name one are different facts, and only the first is a
// finding about how far AI use has spread.
func projectsFigure(projects int, breadthKnown bool) Figure {
	if !breadthKnown {
		return Figure{Label: "projects", Value: "—", Note: "no usage row in this window names a project"}
	}
	return Figure{Label: "projects", Value: strconv.Itoa(projects)}
}

// adoptionDirection keeps a trend nobody could read apart from one that did not move.
func adoptionDirection(tr *trend) string {
	switch {
	case !tr.readable():
		return "Last two full UTC weeks -- token direction cannot be read: " + tr.reason() + "."
	case tr.change() > 0:
		return "Token use is up in the last full UTC week compared with the full UTC week before it."
	case tr.change() < 0:
		return "Token use is down in the last full UTC week compared with the full UTC week before it."
	default:
		return "Token use is unchanged in the last full UTC week compared with the full UTC week before it."
	}
}

// adoptionPurity blends breadth (projects, saturating at adoptionBreadthTarget) and
// trend into a 0..1 "how broadly and actively AI is used" score. An unknowable breadth is the
// neutral half rather than the worst one: averaging a zero in would score a window down for a
// field its source never wrote.
func adoptionPurity(projects int, changePct float64, trendKnown, breadthKnown bool) float64 {
	breadth := neutralPurity
	if breadthKnown {
		breadth = clamp01(float64(projects) / adoptionBreadthTarget)
	}
	return clamp01((breadth + trendPurity(changePct, trendKnown)) / 2)
}
