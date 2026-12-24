package share

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/assaio/assaio/internal/report"
)

// ledgerFit is the call share.html.tmpl sizes a ledger note with: the lines it may take and the
// size it shrinks to at most.
var ledgerFit = regexp.MustCompile(`const note = fitText\(s\.Note \|\| '', u\(COLW\), (\d+), ts\(\d+\) \* k, (ts\(\d+\) \* k), 400\)`)

// TestTheLongestLedgerNoteFitsTheLinesItsSceneAllows: fitText drops the lines a note has no room
// for, and on a ledger note those lines carry the limit of the figure above it. The line count and
// the smallest size are read from the template; the column, the advance and the tall scale are
// this test's own, and the template's script does not run here.
func TestTheLongestLedgerNoteFitsTheLinesItsSceneAllows(t *testing.T) {
	const (
		column  = 944.0 // COLW
		advance = 0.62  // widest character of the font stack, in ems
	)
	m := ledgerFit.FindStringSubmatch(templateSource)
	if m == nil {
		t.Fatal("the template no longer sizes a ledger note the way this test reads it")
	}
	maxLines, err := strconv.Atoi(m[1])
	if err != nil {
		t.Fatal(err)
	}
	notes := map[string]string{
		"per 100 lines": perHundredNote(&facts{lineRate: report.LineRateBasis{Tokens: 1, LineRows: 1, LineBlindRows: 1, LineBlindTokens: 1e9}}),
		"plan": planNote(&facts{
			planCost: 999_999.99, apiEquiv: "~$999,999.99/mo", belowPlan: true, pricedCoverage: "100%",
		}),
	}
	for frame, scale := range map[string]float64{"1:1": 1, "9:16": 1.35} {
		perLine := int(column / (frameSize(t, m[2], scale) * advance))
		for name, note := range notes {
			if got := len(wrap(note, perLine)); got > maxLines {
				t.Errorf("%s: the %s note takes %d lines of %d characters, the frame keeps %d: %q", frame, name, got, perLine, maxLines, note)
			}
		}
	}
}
