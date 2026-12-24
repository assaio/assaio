package analyze

import (
	"fmt"
	"strconv"

	"github.com/assaio/assaio/internal/layer"

	"github.com/assaio/assaio/internal/humanize"

	"github.com/assaio/assaio/internal/parser"
)

const (
	rhythmName     = "rhythm"
	rhythmTitle    = "Work Rhythm"
	rhythmDescribe = "Work Rhythm shows off-hours and weekend starts and the 95th percentile of focused time -- 95% of sessions with recorded focused time were at or below that duration."
	// rhythmHowToRead is Result.HowToRead for this validator -- see its doc comment.
	rhythmHowToRead = "A local store covers one machine. Grading session times would judge an individual's working hours -- something assaio does not do. The hour bands are assaio's own. Compare them with the schedule you know."
	// rhythmDayStart and rhythmDayEnd bound the band this metric calls ordinary hours; a
	// session starting outside them, or on a weekend, is counted off-hours. They are assaio's
	// own boundary and nobody's contract, which is why every surface prints them.
	rhythmDayStart = 8
	rhythmDayEnd   = 18
	// rhythmMarathonMinutes is the focused-work length at which a session counts as a
	// marathon -- long enough that both context and attention degrade.
	rhythmMarathonMinutes = 90
	// rhythmMinSessions is the floor below which timing shares are too thin to describe: two
	// evening sessions are a coincidence, not a pattern.
	rhythmMinSessions = 5
)

func init() { Register(rhythmValidator{}) }

// rhythmValidator reads the window's working pattern: when sessions start and how long
// the longest focused stretches run.
type rhythmValidator struct{}

func (rhythmValidator) Name() string       { return rhythmName }
func (rhythmValidator) Title() string      { return rhythmTitle }
func (rhythmValidator) Describe() string   { return rhythmDescribe }
func (rhythmValidator) Layer() layer.Layer { return layer.Activity } // when sessions run

//nolint:gocritic // Input is a small value bundle required by the Validator interface; analyzed once per CLI run, not a hot path.
func (rhythmValidator) Analyze(in Input) Result {
	r := Result{Name: rhythmName, Title: rhythmTitle, Describe: rhythmDescribe, HowToRead: rhythmHowToRead}
	if len(in.Sessions) == 0 {
		r.noData("sessions", "No usage in this window.")
		return r
	}
	scope := ScopeSessions(in.Sessions)
	timed := timedSessions(scope.Counted)
	if len(timed) == 0 {
		r.noData("sessions", rhythmEmptyTakeaway(&scope))
		r.Caveats = []string{scope.Caveat("every figure here")}
		return r
	}
	// When work starts is readable from any source that stamps a session; how long it ran is
	// not. Focused minutes are the gaps between turns, so a whole-session record has none to
	// measure and its structural zero would read as a session that finished in an instant.
	paced := sessionsAnswering(timed, parser.SignalActiveMinutes)
	r.restsOn(len(timed), scope.Noun())
	// The reach declared is the length half's, but only while there is a length half to
	// narrow: with none, the timing figures still stand, and declaring zero would print
	// "nothing in this window can answer it" above an off-hours share. The withheld Read and
	// the takeaway carry that half's absence instead.
	reach := len(paced)
	if reach == 0 {
		reach = len(timed)
	}
	r.covering(shareOf(int64(reach), int64(scope.Total())))
	p := buildRhythm(timed, paced)
	// Both halves need the floor, not just the window: a marathon share read off two timed
	// sessions is the same coin flip as an off-hours share read off two.
	sufficient := len(timed) >= rhythmMinSessions && len(paced) >= rhythmMinSessions

	length := func(f Figure) Figure {
		return scope.basisFigure(in.Sessions, f, "it", len(paced), parser.SignalActiveMinutes)
	}

	r.Read = rhythmRead(sufficient)
	r.Purity = neutralPurity
	r.Figures = []Figure{
		scope.countFigure("sessions timed", len(timed)),
		{Label: "off-hours", Value: humanize.PercentAt(p.OffHoursShare, 0), Note: "outside " + OrdinaryHours() + " on a weekday, or any weekend hour"},
		{Label: "weekend", Value: humanize.PercentAt(p.WeekendShare, 0), Note: "of the same sessions; also counted in off-hours"},
		length(Figure{Label: "focused time per session", Value: minutesLabel(p.P95ActiveMinutes) + " p95", Note: "focused work"}),
		length(Figure{
			Label: "marathons", Value: humanize.PercentAt(p.MarathonShare, 0),
			Note: "over " + strconv.Itoa(rhythmMarathonMinutes) + " min focused, assaio's own line",
		}),
	}
	r.Bars = rhythmBands(p.Bands)
	r.Takeaway = rhythmTakeaway(scope.Noun(), len(timed), len(paced), p)
	r.Caveats = append(
		r.Caveats,
		scope.Caveat("every figure here"),
		"Prov.: hours are read in this machine's local timezone; sessions recorded in another zone land in the wrong band. \"Ordinary hours\" here means "+OrdinaryHours()+" on a weekday, which is assaio's own band and not a claim about anyone's contract.",
		"No verdict on purpose -- a local store covers one machine, and assaio does not judge an individual's working hours. The hour bands let you interpret the figures against the schedule you know.",
	)
	if len(paced) < len(timed) {
		r.Caveats = append(r.Caveats, rhythmCoverageCaveat(len(paced), len(timed)))
	}
	return r
}

// rhythmCoverageCaveat states how many sessions the length figures rest on, so the ones a
// source could not time read as absent rather than as instant.
func rhythmCoverageCaveat(paced, timed int) string {
	return fmt.Sprintf(
		"Prov.: Session length covers %d of %d timed sessions in scope. Their sources record focused minutes. The rest are excluded and do not count as zero-length sessions.",
		paced, timed,
	)
}

// OrdinaryHours renders the weekday hours this metric treats as ordinary, so any surface quoting
// the off-hours share prints the boundary it was counted against.
func OrdinaryHours() string {
	return strconv.Itoa(rhythmDayStart) + ":00-" + strconv.Itoa(rhythmDayEnd) + ":00"
}

// rhythmRead never judges. Off-hours work is a scheduling fact whose meaning belongs to whoever
// knows the schedule -- a timezone assaio read wrong, an on-call week, a preference -- and on a
// local store the subject of any verdict here is one named person.
func rhythmRead(sufficient bool) Read {
	if !sufficient {
		return noDataRead
	}
	return reportedRead
}

// rhythmTakeaway describes and stops. Below the session floor it says which half is too thin to
// describe, which is a different statement from declining to grade it.
func rhythmTakeaway(noun string, timed, paced int, p rhythmProfile) string {
	switch {
	case timed < rhythmMinSessions:
		return "Too few " + noun + " have start times to show a timing pattern -- fewer than 5 in this window."
	case paced == 0:
		return "No session counted here is from a source that records focused minutes, so session length is unknown. The timing shares above stand on their own."
	case paced < rhythmMinSessions:
		return "Only " + strconv.Itoa(paced) + " of the " + strconv.Itoa(timed) + " " + noun +
			" timed here came from sources that record focused minutes. Fewer than 5 is too few to assess length. The timing shares stand on their own."
	default:
		return humanize.PercentAt(p.OffHoursShare, 0) + " of timed " + noun + " started outside " + OrdinaryHours() +
			" or on a weekend. Across all timed " + noun + " whose source records focused minutes, " +
			humanize.PercentAt(p.MarathonShare, 0) + " ran for more than " + strconv.Itoa(rhythmMarathonMinutes) +
			" focused minutes, regardless of start time. The log cannot say what either share means for how work is scheduled."
	}
}

// rhythmEmptyTakeaway separates a window whose sessions are all outside the scope from one whose
// counted sessions carry no start time.
func rhythmEmptyTakeaway(scope *SessionScope) string {
	const cannot = "session timing is unknown"
	if len(scope.Counted) == 0 {
		return scope.nothingCounted(cannot)
	}
	return "No session counted here records a start time, so " + cannot + "."
}
