package store

import (
	"context"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/usage"
)

// TestStepsChangedComparesTheEndsOfAPass: a fork's preamble shifts the position of every step it
// repeats, so its carriers never agree and only the state each pass leaves can be compared.
func TestStepsChangedComparesTheEndsOfAPass(t *testing.T) {
	at := time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)
	step := func(ordinal int64, kind, model string) usage.Step {
		return usage.Step{
			Tool: "claude-code", SessionID: "s1", Timeline: "main", DedupeKey: "k1:0", Timestamp: at,
			Ordinal: ordinal, Kind: kind, Model: model,
		}
	}
	origin, fork := step(1, usage.StepRead, "m"), step(2, usage.StepRead, "m")
	unnamed := step(2, usage.StepRead, "")
	tests := []struct {
		name          string
		stored, again []usage.Step
		want          int
	}{
		{"the same carriers in the same order", []usage.Step{origin, fork}, []usage.Step{origin, fork}, 0},
		{"a later carrier reclassifies it", []usage.Step{origin, fork}, []usage.Step{origin, step(2, usage.StepEdit, "m")}, 1},
		{"a new carrier moves it", []usage.Step{origin}, []usage.Step{origin, fork}, 1},
		{"a name arrives where there was none", []usage.Step{unnamed}, []usage.Step{origin, fork}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			st := openTempStore(t)
			for i, pass := range [][]usage.Step{tt.stored, tt.again} {
				run := st.NewLocalRun(true)
				for j := range pass {
					if _, err := run.InsertSteps(ctx, pass[j:j+1]); err != nil {
						t.Fatal(err)
					}
				}
				want := 0
				if i == 1 {
					want = tt.want
				}
				if got, err := run.StepsChanged(ctx); err != nil || got != want {
					t.Errorf("pass %d: changed = %d (err %v), want %d", i+1, got, err, want)
				}
			}
		})
	}
}
