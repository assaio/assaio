package snapshot

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"

	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/pricing"
	"github.com/assaio/assaio/internal/store"
)

// keyBytes is how much of the digest identifies a record: 128 bits.
const keyBytes = 16

func buildUsage(rows []store.SnapshotRecord, t pricing.Table, refs *repositories, o *Options) []Usage {
	out := make([]Usage, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		out = append(out, Usage{
			Type: "usage", Key: recordKey(r.Tool, r.DedupeKey), Ts: stamp(r.Timestamp),
			Tool: r.Tool, Model: text(r.Model), Granularity: r.Granularity,
			Entrypoint: text(r.Entrypoint), Session: r.SessionID, Sidechain: sidechain(r),
			Project: renamed(o.Project, r.Project), Repository: refs.ofRecord(r),
			Tokens: tokensOf(r), Activity: activityOf(r),
			Labels: Labels{
				Skill: renamed(o.Label, r.Skill), Agent: renamed(o.Label, r.Agent),
				CacheMissReason: text(r.CacheMissReason),
			},
			Cost: costOf(r, t), State: "current",
		})
	}
	slices.SortFunc(out, func(a, b Usage) int {
		return cmp.Or(cmp.Compare(a.Ts, b.Ts), cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Key, b.Key))
	})
	return out
}

// recordKey is a digest because the store's own key can carry a file fingerprint or a sub-agent id
// somebody named. The session id is not what it hides: that travels unchanged on the record, as the
// opaque id a consumer joins on.
func recordKey(tool, dedupe string) string {
	sum := sha256.Sum256([]byte(tool + "\x00" + dedupe))
	return hex.EncodeToString(sum[:keyBytes])
}

// sidechain is null for a source that never marks a sub-agent: false would say none ran.
func sidechain(r *store.SnapshotRecord) *bool {
	if !parser.Answers(r.Tool, parser.SignalAgentTokens) {
		return nil
	}
	return new(r.Sidechain > 0)
}

// tokensOf keeps a stored count above zero whatever the registry says: a parser plugin may state
// a counter its protocol does not promise, `report` totals and prices it, and dropping it would
// leave the two totals apart with nothing naming the difference.
func tokensOf(r *store.SnapshotRecord) Tokens {
	counted := func(v int64, signal string) *int64 {
		if v == 0 && !parser.Answers(r.Tool, signal) {
			return nil
		}
		return &v
	}
	return Tokens{
		Input:        counted(r.InputTokens, parser.SignalTokensInput),
		Output:       counted(r.OutputTokens, parser.SignalTokensOutput),
		CacheRead:    counted(r.CacheReadTokens, parser.SignalTokensCacheRead),
		CacheWrite:   counted(r.CacheWriteTokens, parser.SignalTokensCacheWrite),
		CacheWrite1h: counted(r.CacheWrite1hTokens, parser.SignalTokensCacheWrite1h),
		Reasoning:    counted(r.ReasoningTokens, parser.SignalTokensReasoning),
	}
}

func (t *Tokens) billable() int64 {
	var sum int64
	for _, v := range []*int64{t.Input, t.Output, t.CacheRead, t.CacheWrite} {
		if v != nil {
			sum += *v
		}
	}
	return sum
}

// activityOf withholds an unanswered count even when the store holds one: a source that records
// only some of its failures has a partial figure, not a smaller one.
func activityOf(r *store.SnapshotRecord) Activity {
	answered := func(v int64, signal string) *int64 {
		if !parser.Answers(r.Tool, signal) {
			return nil
		}
		return &v
	}
	a := Activity{
		LinesAdded:   answered(r.LinesAdded, parser.SignalLinesAdded),
		LinesRemoved: answered(r.LinesRemoved, parser.SignalLinesRemoved),
		Edits:        answered(r.Edits, parser.SignalEditsCount),
		ToolCalls:    answered(r.ToolCalls, parser.SignalToolCallsCount),
		Rejected:     answered(r.Rejected, parser.SignalRejectedCount),
		Compactions:  answered(r.Compactions, parser.SignalCompactionsCount),
		ReworkLines:  answered(r.ReworkLines, parser.SignalReworkLines),
	}
	// Calls with no purpose mean the row was read by a build that recorded neither the split nor
	// the errors, so both are unknown rather than zero.
	if r.ToolCalls > 0 && r.ToolReads+r.ToolSearches+r.ToolCommands+r.ToolWrites+r.ToolOther == 0 {
		return a
	}
	a.ToolReads = answered(r.ToolReads, parser.SignalToolCallsCount)
	a.ToolSearches = answered(r.ToolSearches, parser.SignalToolCallsCount)
	a.ToolCommands = answered(r.ToolCommands, parser.SignalToolCallsCount)
	a.ToolWrites = answered(r.ToolWrites, parser.SignalToolCallsCount)
	a.ToolOther = answered(r.ToolOther, parser.SignalToolCallsCount)
	a.ToolErrors = answered(r.ToolErrors, parser.SignalToolErrorsCount)
	return a
}
