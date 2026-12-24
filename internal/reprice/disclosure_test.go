package reprice

import (
	"strings"
	"testing"

	"github.com/assaio/assaio/internal/store"
)

// The price table does list long-context rates, so a window priced without them has to say so
// whatever else it holds.
func TestAssumptionsStateTheBaseRateForLongContext(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows []store.UsageRow
		plan float64
	}{
		{name: "an empty window"},
		{name: "a window without cache reads", rows: []store.UsageRow{row("big", 1_000_000, 100_000, 0, 0)}},
		{name: "a flat plan configured", rows: []store.UsageRow{row("big", 1_000_000, 100_000, 10_000_000, 0)}, plan: 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := input(tc.rows, tc.plan)
			joined := strings.Join(Compute(&in, Options{}).Assumptions, " ")
			for _, want := range []string{"priced at its model's base rate", "lists higher long-context rates"} {
				if !strings.Contains(joined, want) {
					t.Errorf("assumptions = %q, want %q stated", joined, want)
				}
			}
		})
	}
}
