// Package report aggregates stored usage rows into priced report rows and renders
// them as a table, JSON, or CSV.
package report

import (
	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/pricing"
	"github.com/assaio/assaio/internal/store"
)

// Row is one day/tool/model/project/entrypoint usage group with its computed cost.
type Row struct {
	// Day, Tool, Model identify the usage group.
	Day   string `json:"day"`
	Tool  string `json:"tool"`
	Model string `json:"model"`
	// Project, Entrypoint further narrow the usage group.
	Project    string `json:"project"`
	Entrypoint string `json:"entrypoint"`
	// Member is "" for purely local usage; non-empty only on a central store synced
	// from a team member. It is a pseudonym unless the export explicitly asked for raw
	// names -- see MemberIdentity.
	Member string `json:"member"`
	// Granularity is "turn" for per-request records, "session" for session-aggregate
	// sources, or GranularityMixed once a group has merged both. It travels with the row
	// because a session aggregate summed into a per-turn total reads as per-turn, and
	// nothing downstream could tell the difference otherwise.
	Granularity string `json:"granularity"`
	// In, Out, CacheRead and CacheWrite are the terms a token total and a cost add up: 0 where
	// nothing was recorded, so none is the figure a reader is shown. The Recorded fields are.
	In         int64 `json:"-"`
	Out        int64 `json:"-"`
	CacheRead  int64 `json:"-"`
	CacheWrite int64 `json:"-"`
	// InRecorded, OutRecorded and CacheReadRecorded are nil where no source behind the row keeps
	// that counter: Antigravity CLI publishes none of them.
	InRecorded        *int64 `json:"in"`
	OutRecorded       *int64 `json:"out"`
	CacheReadRecorded *int64 `json:"cache_read"`
	// CacheWriteRecorded is CacheWrite where a source behind the row keeps a cache-write
	// counter, and nil where none does: Codex and Gemini CLI publish no such counter, and a zero
	// would claim they wrote nothing to cache.
	CacheWriteRecorded *int64 `json:"cache_write"`
	// CacheWrite1h is the part of CacheWrite bought at the 1-hour cache lifetime, billed at its
	// own rate -- a subset, never added to it. It is nil when no source behind the row states
	// the tier: those writes are billed at the standard rate, and a zero would claim every one
	// of them was the short-lived kind.
	CacheWrite1h *int64 `json:"cache_write_1h"`
	// CacheWriteTiered is the part of CacheWrite from sources that state the tier, which is
	// the only population CacheWrite1h can be a share of.
	CacheWriteTiered int64 `json:"cache_write_tiered"`
	// Reasoning is the part of Out spent thinking, a subset never added to it. It is nil when no
	// source behind the row counts it apart from the rest of its output.
	Reasoning *int64 `json:"reasoning"`
	// OutReasoningCounted is the part of Out from sources that count reasoning apart, which is the
	// only population Reasoning can be a share of.
	OutReasoningCounted int64 `json:"out_reasoning_counted"`
	// Cost is the USD cost computed from the pricing table; nil when the model is unpriced.
	Cost *float64 `json:"cost"`
	// Priced reports whether Cost was computed from a known model price.
	Priced bool `json:"priced"`
	// CacheEff is CacheRead / (In + CacheRead); nil when both are zero.
	CacheEff *float64 `json:"cache_eff"`
	// HasUnpriced reports whether this row aggregates any usage with an unknown model
	// price, meaning Cost excludes that usage.
	HasUnpriced bool `json:"has_unpriced"`
	// Tokened reports whether any usage in this row came from a source that counts tokens at
	// all. False means the four token cells and the cost are absent rather than zero: a source
	// like Antigravity CLI publishes no counter anywhere in its format, and "0 in, 0 out,
	// $0.00" is a claim about someone's spend drawn from a field their tool never kept
	// (ADR 0011). It is the token column's LineCapable.
	Tokened bool `json:"tokened"`
	// UnpricedTokens is how much of In+Out+CacheRead+CacheWrite carried no known price.
	// HasUnpriced says a cost is incomplete; this says by how much, which is the difference
	// between a rounding error and a headline that is half the real figure. It rides on the
	// row so an aggregate can total it without a second pricing pass.
	UnpricedTokens int64 `json:"unpriced_tokens"`
	// Task, Outcome and Difficulty are the session annotations this group belongs to, and
	// are populated only when the caller grouped by one of them (store.UsageByLabel).
	Task       string `json:"task,omitempty"`
	Outcome    string `json:"outcome,omitempty"`
	Difficulty string `json:"difficulty,omitempty"`
}

// cacheEff returns CacheRead / (in + CacheRead), or nil when both are zero.
func cacheEff(in, cacheRead int64) *float64 {
	if in+cacheRead == 0 {
		return nil
	}
	eff := float64(cacheRead) / float64(in+cacheRead)
	return &eff
}

// Build prices each usage row against t, matching the model exactly first and falling
// back to pricing.NormalizeModel. Unmatched models are returned with Priced=false and
// Cost=nil. Member names come back pseudonymous; BuildIdentified is the way to ask for
// the raw ones, and it is a different function name so that asking is greppable.
func Build(rows []store.UsageRow, t pricing.Table) []Row {
	return build(rows, t, MemberPseudonymous)
}

// BuildIdentified is Build with raw member names kept, for an operator who has explicitly
// asked to export identifiable rows.
func BuildIdentified(rows []store.UsageRow, t pricing.Table) []Row {
	return build(rows, t, MemberIdentified)
}

func build(rows []store.UsageRow, t pricing.Table, id MemberIdentity) []Row {
	out := make([]Row, 0, len(rows))
	for i := range rows {
		u := &rows[i]
		r := Row{
			Day: u.Day, Tool: u.Tool, Model: u.Model, Project: u.Project, Entrypoint: u.Entrypoint, Member: u.Member,
			Granularity: u.Granularity, Tokened: parser.Answers(u.Tool, parser.SignalTokensTotal),
			In: u.In, Out: u.Out, CacheRead: u.CacheRead, CacheWrite: u.CacheWrite,
			InRecorded:         recordedCount(u.Tool, parser.SignalTokensInput, u.In),
			OutRecorded:        recordedCount(u.Tool, parser.SignalTokensOutput, u.Out),
			CacheReadRecorded:  recordedCount(u.Tool, parser.SignalTokensCacheRead, u.CacheRead),
			CacheWriteRecorded: recordedCount(u.Tool, parser.SignalTokensCacheWrite, u.CacheWrite),
			Reasoning:          recordedCount(u.Tool, parser.SignalTokensReasoning, u.Reasoning),
			Task:               u.Task, Outcome: u.Outcome, Difficulty: u.Difficulty,
		}
		if r.Reasoning != nil {
			r.OutReasoningCounted = u.Out
		}
		if parser.Answers(u.Tool, parser.SignalTokensCacheWrite1h) {
			long := u.CacheWrite1h
			r.CacheWrite1h = &long
			r.CacheWriteTiered = u.CacheWrite
		}
		if cost, ok := t.CostTokens(u.Model, pricing.Tokens{In: u.In, Out: u.Out, CacheWrite: u.CacheWrite, CacheRead: u.CacheRead, CacheWrite1h: u.CacheWrite1h}); ok {
			r.Cost = &cost
			r.Priced = true
		} else {
			r.HasUnpriced = true
			r.UnpricedTokens = r.In + r.Out + r.CacheRead + r.CacheWrite
		}
		r.CacheEff = cacheEff(r.In, r.CacheRead)
		out = append(out, r)
	}
	resolveMembers(out, id)
	return out
}
