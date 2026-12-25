package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
)

// TestATokenTrendSumsWhatItsFloorCounts: a source this build does not know, stored by a newer one,
// has counted tokens. Left out of the sums and kept in the floor, it would silence every direction.
func TestATokenTrendSumsWhatItsFloorCounts(t *testing.T) {
	var rows []store.UsageRow
	for d := range 20 {
		n := int64(1_000_000)
		if d < 8 {
			n = 2_000_000
		}
		rows = append(rows, store.UsageRow{Day: validatorsTestNow.AddDate(0, 0, -d).Format("2006-01-02"), Tool: "from-a-newer-build", Model: "x", In: n})
	}
	in := BuildInput(rows, nil, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
	got := figureFor(mustGet(t, burnName).Analyze(in).Figures, tokensTrend.label)
	if !strings.HasPrefix(got.Value, "+") {
		t.Errorf("trend = %q (%s), want a rise", got.Value, got.Note)
	}
}
