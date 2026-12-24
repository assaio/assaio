package codex

import (
	"strings"
	"testing"

	"github.com/assaio/assaio/internal/parser"
)

func TestParseCountsUsageAfterAnOverLongLine(t *testing.T) {
	long := `{"type":"response_item","payload":{"type":"message","content":"` +
		strings.Repeat("x", parser.MaxLineBytes) + `"}}` + "\n"
	for _, tc := range []struct {
		name    string
		log     string
		skipped int
	}{
		{name: "no long line", log: header("s1") + tokenCountLine(100, 40, 10) + tokenCountLine(300, 40, 30)},
		{
			name:    "a long line between two totals",
			log:     header("s1") + tokenCountLine(100, 40, 10) + long + tokenCountLine(300, 40, 30),
			skipped: 1,
		},
		{
			name:    "a long last line",
			log:     header("s1") + tokenCountLine(100, 40, 10) + tokenCountLine(300, 40, 30) + strings.TrimSuffix(long, "\n"),
			skipped: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recs, skipped, err := Parse(strings.NewReader(tc.log))
			if err != nil {
				t.Fatalf("an over-long line must not fail the file: %v", err)
			}
			if skipped != tc.skipped {
				t.Errorf("skipped = %d, want %d", skipped, tc.skipped)
			}
			if len(recs) != 2 {
				t.Fatalf("got %d records, want 2", len(recs))
			}
			if recs[1].InputTokens != 200 || recs[1].OutputTokens != 20 {
				t.Errorf("second turn = %d in, %d out, want 200 in, 20 out", recs[1].InputTokens, recs[1].OutputTokens)
			}
		})
	}
}
