package snapshot

import (
	"cmp"
	"slices"

	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/trace"
	"github.com/assaio/assaio/internal/usage"
)

func buildSessions(rows []store.SessionRow, refs *repositories, o *Options) []Session {
	out := make([]Session, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		s := Session{
			Type: "session", Session: r.SessionID, Tool: r.Tool, StartClass: trace.StartClass(r), Model: text(r.Model),
			Project: renamed(o.Project, r.Project), Repository: refs.ofSession(r),
			FirstTs: stamp(r.FirstTs), LastTs: stamp(r.LastTs),
			OutputTokens: answeredBy(r.Tool, r.OutputTokens, parser.SignalTokensOutput),
			Edits:        answeredBy(r.Tool, r.Edits, parser.SignalEditsCount),
			Compactions:  answeredBy(r.Tool, r.Compactions, parser.SignalCompactionsCount),
		}
		// Every per-turn figure reads turn-grain rows only, so a session holding none has no
		// turn count, gap or context size to state.
		if r.Turns > 0 {
			s.Turns = answeredBy(r.Tool, r.Turns, parser.SignalTurnsCount)
			s.ActiveMinutes = answeredBy(r.Tool, r.ActiveMinutes, parser.SignalActiveMinutes)
			s.PeakContextTokens = answeredBy(r.Tool, r.PeakContextTokens,
				parser.SignalTurnsCount, parser.SignalTokensInput, parser.SignalTokensCacheRead)
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Session) int {
		return cmp.Or(cmp.Compare(a.FirstTs, b.FirstTs), cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Session, b.Session))
	})
	return out
}

// answeredBy is v, null unless tool answers every signal the figure needs.
func answeredBy[T any](tool string, v T, signals ...string) *T {
	for _, id := range signals {
		if !parser.Answers(tool, id) {
			return nil
		}
	}
	return &v
}

// buildSteps numbers each session's timelines in the order the store returns them.
func buildSteps(rows []usage.Step) []Step {
	out := make([]Step, 0, len(rows))
	timeline := 0
	for i := range rows {
		r := &rows[i]
		switch {
		case r.Timeline == "":
			timeline = 0
		case i == 0 || rows[i-1].SessionID != r.SessionID:
			timeline = 1
		case rows[i-1].Timeline != r.Timeline:
			timeline++
		}
		s := Step{
			Type: "step", Session: r.SessionID, Timeline: timeline, Seq: r.Ordinal,
			Ts: stamp(r.Timestamp), Kind: r.Kind, Outcome: text(r.Outcome),
		}
		if r.TargetRef != 0 {
			s.Target = new(r.TargetRef)
		}
		out = append(out, s)
	}
	return out
}
