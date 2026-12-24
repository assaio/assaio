package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
)

// TestSessionsPerActiveDayCountsOnlyTheCountedSessionsDays: usage names no session, so a day may
// be credited to the counted sessions only where one of them can have run on it.
func TestSessionsPerActiveDayCountsOnlyTheCountedSessionsDays(t *testing.T) {
	session := func(entrypoint string, first, last int) store.SessionRow {
		return store.SessionRow{
			SessionID: "s", Tool: deepTool, Entrypoint: entrypoint,
			FirstTs: time.Date(2026, 7, first, 0, 30, 0, 0, time.UTC),
			LastTs:  time.Date(2026, 7, last, 23, 30, 0, 0, time.UTC),
		}
	}
	usage := func(entrypoint string, days ...string) (out []store.UsageRow) {
		for _, d := range days {
			out = append(out, store.UsageRow{Day: d, Tool: deepTool, Entrypoint: entrypoint, In: 1})
		}
		return out
	}
	mixed := session("", 12, 12)
	mixed.MixedEntrypoints = true
	for _, tc := range []struct {
		name       string
		sessions   []store.SessionRow
		usage      []store.UsageRow
		want, note string
	}{
		{
			"a mixed session's own day is not one of theirs",
			[]store.SessionRow{session("cli", 10, 10), session("cli", 10, 10), mixed},
			usage("cli", "2026-07-10", "2026-07-12"), "2.0", "more than one start may add a day",
		},
		{
			"a session over midnight ran on both days",
			[]store.SessionRow{session("cli", 10, 11)},
			usage("cli", "2026-07-10", "2026-07-11"), "0.5", "over the days they ran",
		},
		{
			"a resumed session's idle days are not active ones",
			[]store.SessionRow{session("cli", 6, 11), session("cli", 11, 11), session("cli", 11, 11)},
			usage("cli", "2026-07-06", "2026-07-08", "2026-07-11"), "1.0", "over the days they ran",
		},
		{
			"a scripted day inside the span is not one",
			[]store.SessionRow{session("cli", 6, 8), session("exec", 7, 7)},
			append(usage("cli", "2026-07-06", "2026-07-08"), usage("exec", "2026-07-07")...), "0.5", "over the days they ran",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope := ScopeSessions(tc.sessions)
			got := scope.sessionsPerActiveDay(tc.usage)
			if got.Value != tc.want || !strings.Contains(got.Note, tc.note) {
				t.Errorf("sessions/active-day = %q (%s), want %q (%s)", got.Value, got.Note, tc.want, tc.note)
			}
		})
	}
}
