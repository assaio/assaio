package analyze

import (
	"sort"
	"strconv"

	"github.com/assaio/assaio/internal/layer"

	"github.com/assaio/assaio/internal/humanize"
	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/store"
)

const (
	turnEffName      = "turn-efficiency"
	turnEffTitle     = "Turn Efficiency"
	turnEffDescribe  = "For code-producing sessions (at least one recorded file edit), shows the one-shot rate (share with at most 2 turns in all), median turns per session and median output tokens per turn."
	turnEffHowToRead = "One-shot means a recorded file edit and at most 2 turns in all. The log shows neither task size nor quality and cannot tell an easy task from a good prompt. Long sessions can be deliberate, careful work. Rates are directional, never grades or personal scores."
	// turnEffOneShotMax is the turn count at or below which a code-producing session is one-shot.
	turnEffOneShotMax = 2
	// turnEffMinCodeSessions is the floor below which the one-shot rate is too thin to read.
	turnEffMinCodeSessions = 5
)

func init() { Register(turnEffValidator{}) }

// turnEffValidator measures prompting efficiency over code-producing sessions: how often a
// result lands in one or two turns, the median turns it takes, and output produced per turn.
type turnEffValidator struct{}

func (turnEffValidator) Name() string       { return turnEffName }
func (turnEffValidator) Title() string      { return turnEffTitle }
func (turnEffValidator) Describe() string   { return turnEffDescribe }
func (turnEffValidator) Layer() layer.Layer { return layer.Activity } // the one-shot rate and turns per session

//nolint:gocritic // Input is required by the Validator interface; analyzed once per run, not a hot path.
func (turnEffValidator) Analyze(in Input) Result {
	r := Result{Name: turnEffName, Title: turnEffTitle, Describe: turnEffDescribe, HowToRead: turnEffHowToRead}
	// A session counts here only if its source records both halves of the question: edits,
	// or a zero edit count is the tool's silence and skipping the session as "not
	// code-producing" judges prompting from a field the tool never kept; and turns, since
	// every figure below divides by them and a source that totals a session would make each
	// one read as landing in no turns at all.
	scope := ScopeSessions(in.Sessions)
	edited, coverage := scope.answering(parser.SignalEditsCount, parser.SignalTurnsCount)
	r.covering(coverage)
	var codeSessions, oneShot int64
	var codeTurns, outPerTurn []float64
	for i := range edited {
		s := &edited[i]
		if s.Edits == 0 {
			continue
		}
		codeSessions++
		codeTurns = append(codeTurns, float64(s.Turns))
		if s.Turns <= turnEffOneShotMax {
			oneShot++
		}
		// Output per turn is a third capability beyond edits and turns: a source recording
		// every turn and no token would contribute a structural zero and pull the median of a
		// figure denominated in tokens toward one.
		if s.Turns > 0 && parser.Answers(s.Tool, parser.SignalTokensOutput) {
			outPerTurn = append(outPerTurn, float64(s.OutputTokens)/float64(s.Turns))
		}
	}
	if codeSessions == 0 {
		r.noData("code-producing sessions", turnEffEmptyTakeaway(&in, &scope, len(edited)))
		if len(in.Sessions) > 0 {
			r.Caveats = []string{scope.Caveat("this verdict")}
		}
		return r
	}
	r.restsOn(int(codeSessions), "code-producing sessions")
	enough := codeSessions >= turnEffMinCodeSessions
	oneShotRate := fracOf(oneShot, codeSessions)
	sort.Float64s(codeTurns)

	if enough {
		r.Read = reportedRead
	} else {
		r.Read = noDataRead
	}
	r.Purity = neutralPurity
	r.Figures = []Figure{
		{Label: "one-shot rate", Value: humanize.Percent(oneShotRate), Note: "code sessions in <=" + strconv.Itoa(turnEffOneShotMax) + " turns"},
		{Label: "median turns", Value: strconv.FormatFloat(medianAt50(codeTurns), 'f', 0, 64), Note: "per code session"},
		// Stated per figure, because r.covering() above is one number for the whole result and
		// this figure rests on a narrower basis than the two beside it: the sessions whose
		// source also counts output tokens. Left to the shared envelope, the dash here read as
		// an ordinary empty rather than as a third capability the window does not have.
		outputPerTurnFigure(in.Sessions, outPerTurn),
	}
	r.Takeaway = turnEffTakeaway(scope.Noun(), enough, oneShotRate, medianAt50(codeTurns))
	r.Caveats = []string{
		scope.Caveat("every figure here"),
		"Task size is invisible in logs, so a low one-shot rate can mean hard problems, not weak prompting -- directional only.",
	}
	if enough {
		r.Caveats = append(r.Caveats, unsourcedLine("a one-shot rate", ownHistoryWouldSettleIt))
	}
	return r
}

// turnEffEmptyTakeaway separates a window whose counted sessions edited nothing from one that
// counts no session able to say so -- the second says nothing about how anyone prompts.
func turnEffEmptyTakeaway(in *Input, scope *SessionScope, edited int) string {
	switch {
	case len(in.Sessions) == 0:
		return "No sessions in this window."
	case edited == 0:
		return scope.nothingAnswers(in.Sessions, "records file edits and turns", "the one-shot rate is unavailable",
			parser.SignalEditsCount, parser.SignalTurnsCount)
	default:
		return "Among the counted " + scope.Noun() + " from sources that record both file edits and turns, none had a recorded file edit in this window."
	}
}

// outputPerTurnFigure renders the median output tokens per turn of the code-producing sessions, a
// narrower population than the scope's, so its absence names them rather than the scope.
func outputPerTurnFigure(all []store.SessionRow, outPerTurn []float64) Figure {
	f := Figure{Label: "output/turn", Value: "—"}
	switch {
	case len(outPerTurn) > 0:
		sort.Float64s(outPerTurn)
		f.Value, f.Note = humanize.Count(int64(medianAt50(outPerTurn))), "median tokens"
	case !canRecord(all, parser.SignalTurnsCount, parser.SignalTokensOutput):
		f.Note = "no source here records both turns and output tokens"
	default:
		f.Note = "no counted session with edits comes from a source that records both turns and output tokens"
	}
	return f
}

func turnEffTakeaway(noun string, enough bool, oneShotRate, medianTurns float64) string {
	if !enough {
		return "Among the counted " + noun + " from sources that record both file edits and turns, at least one but fewer than 5 had a recorded file edit. That is too few to assess the one-shot rate."
	}
	return humanize.Percent(oneShotRate) + " of code-producing " + noun + " took " +
		strconv.Itoa(turnEffOneShotMax) + " turns or fewer. The median was " +
		strconv.FormatFloat(medianTurns, 'f', 0, 64) + ". A log cannot tell good prompting from an easier task, so no rate here is graded."
}
