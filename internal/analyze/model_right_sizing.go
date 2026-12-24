package analyze

import (
	"strconv"
	"strings"

	"github.com/assaio/assaio/internal/layer"

	"github.com/assaio/assaio/internal/humanize"
	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/trace"
)

const (
	rightSizeName      = "model-right-sizing"
	rightSizeTitle     = "Model Right-Sizing"
	rightSizeDescribe  = "Premium-model turns with no tool calls and fewer than 300 output tokens -- candidates to review for a cheaper or faster model."
	rightSizeHowToRead = "The log does not show how difficult a task was. A short answer can still require a premium model, so these turns are candidates for review. On a flat plan, a cheaper model can be faster and leave more room under rate limits. The plan price stays the same."
	// RightSizeSmallOutput is the output-token ceiling below which a premium turn that called no
	// tool is a downgrade candidate; exported so the CLI passes it to store.TurnSizing.
	RightSizeSmallOutput = 300

	// rightSizeMinTurns is the floor of premium turns with no tool call below which the share is too thin to report.
	rightSizeMinTurns = 20
)

func init() { Register(rightSizeValidator{}) }

// rightSizeValidator flags premium-model turns that called no tool and produced little output -- small tasks a
// cheaper or faster model might have handled -- as candidates to review, not a verdict.
type rightSizeValidator struct{}

func (rightSizeValidator) Name() string       { return rightSizeName }
func (rightSizeValidator) Title() string      { return rightSizeTitle }
func (rightSizeValidator) Describe() string   { return rightSizeDescribe }
func (rightSizeValidator) Layer() layer.Layer { return layer.Activity } // premium turns whose output tokens were small

// Needs declares the per-model turn counts this metric reads at a grain the daily usage
// aggregate hides, and the price table that decides which model is the premium one.
func (rightSizeValidator) Needs() []Capability { return []Capability{CapTurnSizing, CapPrices} }

// WindowScoped: TurnSizing is per-model across the window, with no project dimension.
func (rightSizeValidator) WindowScoped() {}

//nolint:gocritic // Input is required by the Validator interface; analyzed once per run, not a hot path.
func (rightSizeValidator) Analyze(in Input) Result {
	r := Result{Name: rightSizeName, Title: rightSizeTitle, Describe: rightSizeDescribe, HowToRead: rightSizeHowToRead}
	p := premiumTurns(&in)
	if p.turns == 0 {
		r.noData("premium-model turns", "No premium-model turns in this window.")
		return r
	}
	r.covering(fracOf(p.recorded, p.turns))
	r.restsOn(int(p.noCall), "premium-model turns with no tool call")
	enough := p.noCall >= rightSizeMinTurns

	if enough {
		r.Read = reportedRead
	} else {
		r.Read = noDataRead
	}
	r.Purity = neutralPurity
	r.Figures = p.figures()
	r.Takeaway = p.takeaway(enough)
	r.Caveats = []string{
		p.scope(),
		"Task difficulty is invisible -- a short answer can still need the strong model. A prompt to review a few, not a verdict.",
		"On a flat subscription this is about speed and rate limits, not dollar savings.",
		"\"Small output\" is assaio's own definition -- under " + strconv.Itoa(RightSizeSmallOutput) + " output tokens -- not a vendor's, and it counts what a turn produced rather than what it was asked to do.",
	}
	if enough {
		r.Caveats = append(r.Caveats, unsourcedLine("a small-output share", ownHistoryWouldSettleIt))
	}
	return r
}

// premiumSizing is the window's premium-model turns, narrowed to the ones their output can be
// read as the size of. A turn that calls a tool puts its work in the call, so its few output
// tokens say nothing about how small the task was.
type premiumSizing struct {
	turns int64
	// recorded is the part of turns whose source writes tool calls down; elsewhere "called no
	// tool" is the source's silence, and the turn cannot be judged.
	recorded int64
	// noCall is the part of recorded that called no tool, and small the part of noCall under
	// the output ceiling.
	noCall, small int64
	// started splits noCall by how the turn was run, keyed by trace scope. The populations are
	// pooled on purpose: a sub-agent or a script on a premium model is a candidate like any other.
	started map[string]int64
}

func premiumTurns(in *Input) premiumSizing {
	p := premiumSizing{started: map[string]int64{}}
	for i := range in.TurnSizing {
		m := &in.TurnSizing[i]
		if modelTier(m.Model, in.Prices) != tierPremium {
			continue
		}
		p.turns += m.Turns
		for _, t := range m.ByTool {
			if !parser.Answers(t.Tool, parser.SignalToolCallsCount) {
				continue
			}
			p.recorded += t.Turns
			p.noCall += t.NoCallTurns
			p.small += t.SmallNoCallTurns
			p.started[turnScope(&t)] += t.NoCallTurns
		}
	}
	return p
}

// turnScope is the trace scope a turn ran in: a sub-agent's turn is a sub-agent's, however the
// session holding it was started.
func turnScope(t *store.ToolTurns) string {
	if t.Sidechain {
		return trace.SubAgent
	}
	return startScope(t.Entrypoint)
}

func (p *premiumSizing) figures() []Figure {
	candidates := Figure{Label: "downgrade candidates", Value: "—", Note: "no source behind these premium turns records tool calls"}
	if p.recorded > 0 {
		candidates.Value, candidates.Note = humanize.Int(p.small), "to review for a cheaper or faster model"
	}
	return []Figure{
		{Label: "premium turns", Value: humanize.Int(p.turns)},
		{Label: "small-output premium", Value: humanize.PercentOrDash(p.small, p.noCall, 0), Note: "of premium turns with no tool call had under " + strconv.Itoa(RightSizeSmallOutput) + " output tokens"},
		candidates,
	}
}

// scope states which premium turns the share is taken over, and what each excluded part is.
func (p *premiumSizing) scope() string {
	s := "Scope: premium-model turns that called no tool -- " + humanize.Int(p.noCall) + " of " + humanize.Int(p.turns) + "." + p.pooled()
	if called := p.recorded - p.noCall; called > 0 {
		s += " " + humanize.Int(called) + " (" + humanize.PercentOrDash(called, p.turns, 0) +
			") called a tool. These turns are excluded because output length misses the work done in the call."
	}
	if silent := p.turns - p.recorded; silent > 0 {
		s += " " + humanize.Int(silent) + " (" + humanize.PercentOrDash(silent, p.turns, 0) +
			") came from a source that records no tool calls, so assaio cannot assess them."
	}
	return s
}

// pooled states that the turns are counted together however they were run, and what each part is.
func (p *premiumSizing) pooled() string {
	var parts []string
	for _, r := range []struct{ scope, what string }{
		{trace.Interactive, "in terminal sessions"},
		{trace.SubAgent, "inside sub-agents"},
		{trace.Programmatic, "from a script or an SDK caller"},
		{trace.Unstated, "with a start that was not recorded or that this build does not recognize"},
	} {
		if n := p.started[r.scope]; n > 0 {
			parts = append(parts, humanize.Int(n)+" "+r.what)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " They are counted together however they were run: " + strings.Join(parts, ", ") + "."
}

func (p *premiumSizing) takeaway(enough bool) string {
	switch {
	case p.recorded == 0:
		return "No source behind these premium-model turns records tool calls. A small task and a turn that only called a tool look the same in the log."
	case !enough:
		return "Too few premium-model turns without a tool call were logged to interpret the share (fewer than 20)."
	}
	return humanize.Percent(fracOf(p.small, p.noCall)) + " of premium-model turns that called no tool produced fewer than " +
		strconv.Itoa(RightSizeSmallOutput) + " output tokens -- " + humanize.Int(p.small) +
		" to review for a cheaper or faster model. A short answer can still require a strong model. These candidates receive no grade."
}
