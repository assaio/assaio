package snapshot

import (
	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/pricing"
	"github.com/assaio/assaio/internal/store"
)

// costOf prices a record with the call `report` uses. A record of a source that counts no tokens
// is unpriced even under a priced model: its cost would be zero for want of a counter.
func costOf(r *store.SnapshotRecord, t pricing.Table) Cost {
	usd, ok := t.Cost(&r.Record)
	if !ok || (!parser.Answers(r.Tool, parser.SignalCostEstimated) && !hasTokens(r)) {
		return Cost{}
	}
	return Cost{USD: &usd, Priced: true, PriceModel: priceKey(t, r.Model), Retained: t.Retained(r.Model)}
}

func hasTokens(r *store.SnapshotRecord) bool {
	return r.InputTokens+r.OutputTokens+r.CacheReadTokens+r.CacheWriteTokens > 0
}

// priceKey names the entry that priced model, in the order pricing.Table resolves one.
func priceKey(t pricing.Table, model string) *string {
	for _, key := range []string{model, pricing.NormalizeModel(model)} {
		if _, ok := t[key]; ok {
			return &key
		}
	}
	return nil
}
