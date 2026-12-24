package dashboard

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/analyze"
)

// TestAWithheldReadDrawsNoGauge: a bar under a withheld read looks like a position on the scale,
// so only a read that was made gets a gauge, a neutral read included.
func TestAWithheldReadDrawsNoGauge(t *testing.T) {
	empty := analyze.BuildInput(nil, nil, fixturePrices(), fixtureNow, 7*24*time.Hour, analyze.Delegation{})
	tests := []struct {
		name         string
		in           analyze.Input
		wantMeasured []string
	}{
		{"empty input", empty, nil},
		{"measured input", fixtureInput(), []string{"SOLID", "REPORTED"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := RenderHTML(&buf, Build(tt.in, "last 30 days", true, nil, nil)); err != nil {
				t.Fatal(err)
			}
			cells := strings.Split(buf.String(), `<div class="cell `)[1:]
			if len(cells) < len(analyze.Validators()) {
				t.Fatalf("page has %d verdict cells, want at least %d", len(cells), len(analyze.Validators()))
			}
			filled := map[string]bool{}
			for _, cell := range cells {
				_, read, _ := strings.Cut(cell, `cell__read--`)
				_, read, _ = strings.Cut(read, ">")
				read, _, _ = strings.Cut(read, "<")
				hasFill := strings.Contains(cell, "gauge__fill")
				hidden := strings.Contains(cell, `class="gauge gauge--none"`)
				withheld := read == "—" || read == "SET PLAN"
				if hasFill == withheld || hidden != withheld {
					t.Errorf("cell %q: gauge filled = %v, hidden = %v", read, hasFill, hidden)
				}
				filled[read] = hasFill
			}
			for _, read := range tt.wantMeasured {
				if !filled[read] {
					t.Errorf("no filled gauge under a %q read", read)
				}
			}
			if tt.wantMeasured == nil && len(filled) != 1 {
				t.Errorf("empty input printed reads %v, want only the dash", filled)
			}
		})
	}
}
