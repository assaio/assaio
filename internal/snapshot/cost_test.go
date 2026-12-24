package snapshot_test

import (
	"testing"

	"github.com/assaio/assaio/internal/usage"
)

func TestACostNamesTheEntryThatPricedIt(t *testing.T) {
	tests := []struct {
		name, tool, model string
		wantPriced        bool
		wantModel         any
		wantRetained      bool
	}{
		{"exact entry", "claude-code", "claude-sonnet-4-5", true, "claude-sonnet-4-5", false},
		{"context-window suffix", "claude-code", "claude-sonnet-4-5[1m]", true, "claude-sonnet-4-5", false},
		{"entry the table no longer lists", "claude-code", "claude-3-haiku-20240307", true, "claude-3-haiku-20240307", true},
		{"no entry", "claude-code", unpricedModel, false, nil, false},
		{"no token counter to price", "agy", "claude-sonnet-4-5", false, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := fixtureStore(t)
			r := usage.Record{
				Tool: tt.tool, SessionID: "s-cost", DedupeKey: "raw-cost", Model: tt.model,
				Timestamp: at, Granularity: "turn",
			}
			if tt.tool != "agy" {
				r.InputTokens = 100
			}
			reread(t, st, r)
			line := find(t, rawLines(t, export(t, st, false)), "usage", "s-cost")
			if got := lookup(line, "cost.priced"); got != tt.wantPriced {
				t.Errorf("priced = %v, want %v", got, tt.wantPriced)
			}
			if got := lookup(line, "cost.usd") != nil; got != tt.wantPriced {
				t.Errorf("usd present = %v, want %v", got, tt.wantPriced)
			}
			if got := lookup(line, "cost.priceModel"); got != tt.wantModel {
				t.Errorf("priceModel = %v, want %v", got, tt.wantModel)
			}
			if got := lookup(line, "cost.retained"); got != tt.wantRetained {
				t.Errorf("retained = %v, want %v", got, tt.wantRetained)
			}
		})
	}
}
