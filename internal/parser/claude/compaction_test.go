package claude

import (
	"strings"
	"testing"

	"github.com/assaio/assaio/internal/usage"
)

// Every arrangement of the two markers Claude Code has written for one overflow is one event, in
// the records and in the steps alike.
func TestACompactionIsOneEventHoweverItsMarkersAreWritten(t *testing.T) {
	const (
		turn     = `{"type":"assistant","uuid":"a%","sessionId":"s1","timestamp":"2026-03-02T09:00:00Z","message":{"id":"m%","model":"claude-opus-5","usage":{"input_tokens":1,"output_tokens":1},"content":[]}}`
		boundary = `{"type":"system","uuid":"b%","sessionId":"s1","timestamp":"2026-03-02T09:00:02Z","subtype":"compact_boundary"}`
		summary  = `{"type":"user","uuid":"s%","sessionId":"s1","timestamp":"2026-03-02T09:00:03Z","isCompactSummary":true}`
		other    = `{"type":"attachment","uuid":"x%","sessionId":"s1","timestamp":"2026-03-02T09:00:02Z"}`
	)
	tests := []struct {
		name  string
		lines []string
		want  int64
	}{
		{"boundary then summary", []string{turn, boundary, summary}, 1},
		{"summary then boundary", []string{turn, summary, boundary}, 1},
		{"other lines between the two", []string{turn, boundary, other, other, other, summary}, 1},
		{"a boundary alone", []string{turn, boundary, other, turn}, 1},
		{"a summary alone", []string{turn, other, summary}, 1},
		{"two overflows with lines between", []string{turn, boundary, other, summary, turn, boundary, other, summary}, 2},
		{"two overflows written summary first", []string{turn, summary, boundary, turn, summary, boundary}, 2},
		{"a turn between a boundary and a summary", []string{turn, boundary, turn, summary}, 2},
		{"a boundary never answered, then a whole pair", []string{turn, boundary, other, boundary, other, summary}, 2},
		{"before any turn", []string{boundary, other, summary, turn}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var log strings.Builder
			for i, l := range tt.lines {
				log.WriteString(strings.ReplaceAll(l, "%", string(rune('a'+i))) + "\n")
			}
			recs, steps, _, err := ParseAll(strings.NewReader(log.String()))
			if err != nil {
				t.Fatal(err)
			}
			var counted, stepped int64
			for i := range recs {
				counted += recs[i].Compactions
			}
			for i := range steps {
				if steps[i].Kind == usage.StepCompaction {
					stepped++
				}
			}
			if counted != tt.want || stepped != tt.want {
				t.Errorf("records count %d and steps %d, want %d each", counted, stepped, tt.want)
			}
		})
	}
}
