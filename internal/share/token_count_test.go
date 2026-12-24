package share

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/analyze"
	"github.com/assaio/assaio/internal/store"
)

// TestAWindowWithNoTokenCounterPrintsNoTokenCount: a source that counts no tokens leaves the total
// at zero, and the card would print that zero as a measurement.
func TestAWindowWithNoTokenCounterPrintsNoTokenCount(t *testing.T) {
	now := time.Date(2026, 8, 16, 20, 0, 0, 0, time.Local)
	for _, tc := range []struct {
		name, tool string
		tokens     int64
		want       bool
	}{
		{"a source with no token counter", "agy", 0, false},
		{"a source that counts tokens", "claude-code", 412_000, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			usage := []store.UsageRow{{Day: "2026-08-16", Tool: tc.tool, Model: "m", In: tc.tokens}}
			in := analyze.BuildInput(usage, startedBy(tc.tool, "", 3, now), nil, now, 7*24*time.Hour, analyze.Delegation{})
			in.HistoryStart = now.AddDate(0, 0, -2)
			f := gather(&in, index(evaluated(&in)))
			f.historyDay = 2
			lines := map[string]string{"day one": pick(&f, false).Line, "scale": scaleSub(&f), "fame": fameLine(&f)}
			for name, line := range lines {
				if got := strings.Contains(line, "tokens"); got != tc.want {
					t.Errorf("%s = %q, want a token count = %v", name, line, tc.want)
				}
			}
			if stat := scaleStats(&f, verdicts{})[0]; (stat.Value == "—") == tc.want {
				t.Errorf("tokens stat = %+v, want a dash only where nothing counts tokens", stat)
			}
		})
	}
}
