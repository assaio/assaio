package analyze

import (
	"strconv"
	"strings"

	"github.com/assaio/assaio/internal/layer"

	"github.com/assaio/assaio/internal/humanize"

	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/store"
)

const (
	taxonomyName      = "session-taxonomy"
	taxonomyTitle     = "Session Taxonomy"
	taxonomyDescribe  = "Shows session shares by recorded file edits for sources that count them -- conversational (0), light-edit (1 to 10), heavy-edit (over 10)."
	taxonomyHowToRead = "Conversational means the source records file edits but logged none. The log does not say how the session was spent. A session without edits can be useful, so a high share does not show waste. This is a mix, not a scorecard: read it to understand how you use AI, not to push every session toward edits."
	// taxonomyLightMax is the top of the light-edit bucket (inclusive); above it is heavy.
	taxonomyLightMax = 10
	// taxonomyMinSessions is the floor below which the split is too thin to characterize.
	taxonomyMinSessions = 5
)

func init() { Register(taxonomyValidator{}) }

// taxonomyValidator buckets sessions by how much they edited: conversational (no edits),
// light-edit, or heavy-edit -- a descriptive map of how AI is used, never a scorecard.
type taxonomyValidator struct{}

func (taxonomyValidator) Name() string       { return taxonomyName }
func (taxonomyValidator) Title() string      { return taxonomyTitle }
func (taxonomyValidator) Describe() string   { return taxonomyDescribe }
func (taxonomyValidator) Layer() layer.Layer { return layer.Activity } // the edit volume a session carried

//nolint:gocritic // Input is required by the Validator interface; analyzed once per run, not a hot path.
func (taxonomyValidator) Analyze(in Input) Result {
	r := Result{Name: taxonomyName, Title: taxonomyTitle, Describe: taxonomyDescribe, HowToRead: taxonomyHowToRead}
	if len(in.Sessions) == 0 {
		r.noData("sessions", "No sessions in this window.")
		return r
	}
	// Only sessions from a source that records file edits can be bucketed: elsewhere a zero
	// edit count means the tool never wrote one down, and calling that conversational states
	// what kind of work someone did from a field their tool does not keep.
	scope := ScopeSessions(in.Sessions)
	edited, coverage := scope.answering(parser.SignalEditsCount)
	r.restsOn(len(edited), "sessions with edit capture")
	r.covering(coverage)
	if len(edited) == 0 {
		r.Read = noDataRead
		r.Purity = neutralPurity
		r.Bars = []Bar{}
		r.Takeaway = scope.nothingAnswers(in.Sessions, "records file edits", "the session mix is unknown", parser.SignalEditsCount)
		r.Caveats = []string{scope.Caveat("this mix"), taxonomyCoverageCaveat(&scope, nil, coverage)}
		return r
	}
	var conv, light, heavy int64
	for i := range edited {
		switch e := edited[i].Edits; {
		case e == 0:
			conv++
		case e <= taxonomyLightMax:
			light++
		default:
			heavy++
		}
	}
	total := int64(len(edited))
	editing := light + heavy
	enough := total >= taxonomyMinSessions

	// The label names the window's shape; the key stays neutral because there is no better or
	// worse shape here: the log does not record what a conversational session was spent on, and
	// an editing one is not thereby more productive.
	if enough {
		r.Read = Read{Key: "neutral", Label: taxonomyLabel(conv, editing, total)}
	} else {
		r.Read = noDataRead
	}
	r.Purity = neutralPurity
	r.Figures = []Figure{
		{Label: "conversational", Value: humanize.PercentOrDash(conv, total, 0), Note: "no file edits"},
		{Label: "light-edit", Value: humanize.PercentOrDash(light, total, 0), Note: "1-" + strconv.Itoa(taxonomyLightMax) + " edits"},
		{Label: "heavy-edit", Value: humanize.PercentOrDash(heavy, total, 0), Note: ">" + strconv.Itoa(taxonomyLightMax) + " edits"},
	}
	r.Bars = []Bar{
		taxonomyBar("conversational", conv, total),
		taxonomyBar("light-edit", light, total),
		taxonomyBar("heavy-edit", heavy, total),
	}
	r.Takeaway = taxonomyTakeaway(scope.Noun(), conv, editing, total, enough)
	r.Caveats = []string{
		scope.Caveat("this mix"),
		"Each share uses only the sessions in scope whose source records an edit count. Other sessions in the window are excluded.",
		"Conversational means the source records file edits but logged none in that session. This does not mean the session was idle.",
		"A thrash bucket needs per-session rework, which isn't stored yet, so it isn't split out here.",
	}
	if coverage < 1 {
		r.Caveats = append(r.Caveats, taxonomyCoverageCaveat(&scope, edited, coverage))
	}
	return r
}

// taxonomyCoverageCaveat states how much of the window this mix describes, so the sessions
// left out read as absent rather than as the conversational bucket they would otherwise
// silently join. It names the sources behind the mix, not every source able to be.
func taxonomyCoverageCaveat(scope *SessionScope, edited []store.SessionRow, coverage float64) string {
	sources := ""
	if len(edited) > 0 {
		sources = " (" + strings.Join(sessionTools(edited), ", ") + ")"
	}
	return "Prov.: " + humanize.Percent(coverage) + " of all sessions in the window are sessions " + scope.population() +
		" from a source that records file edits" + sources +
		". The rest are excluded and do not count as conversational."
}

// sessionTools names the tools the sessions came from, alphabetically.
func sessionTools(sessions []store.SessionRow) []string {
	byTool := map[string]int64{}
	for i := range sessions {
		byTool[sessions[i].Tool]++
	}
	return toolsWhere(byTool, func(string) bool { return true })
}

func taxonomyBar(label string, n, total int64) Bar {
	return Bar{Label: label, Value: humanize.Int(n) + " (" + humanize.PercentOrDash(n, total, 0) + ")", Frac: fracOf(n, total)}
}

// taxonomyLabel names the dominant bucket for the faceplate, short enough for the label slot.
func taxonomyLabel(conv, editing, total int64) string {
	switch {
	case conv*2 > total:
		return "Chat-led"
	case editing*2 > total:
		return "Edit-led"
	default:
		return "Mixed"
	}
}

func taxonomyTakeaway(noun string, conv, editing, total int64, enough bool) string {
	switch {
	case !enough:
		return "Too few " + noun + " have edit counts to characterize the mix."
	case conv*2 > total:
		return "Most " + noun + " are conversational -- real work with no file edits. The log does not say what kind."
	case editing*2 > total:
		return "Most " + noun + " produce edits."
	default:
		return "The " + noun + " split about evenly between sessions with and without file edits."
	}
}
