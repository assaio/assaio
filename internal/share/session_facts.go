package share

import (
	"strings"

	"github.com/assaio/assaio/internal/analyze"
)

// sessionShare reads a share the card prints as "of my sessions". It is absent when its validator
// withheld the read, and when it rests on fewer sessions than the ones counted: the sentence names
// all of them.
func sessionShare(v verdicts, validator, label string, counted int64) num {
	r, ok := v[validator]
	if !ok || r.ReadWithheld() || int64(r.Confidence.Samples) < counted {
		return num{}
	}
	return shareOf(v, validator, label)
}

// weekDays is the shortest window whose session timing the card quotes. Below it the days of the
// window decide the share: every session of a Sunday started on a weekend.
const weekDays = 7

// spansAWeek reports whether the window holds at least weekDays of days that could be recorded,
// counted from its own start or from the store's first observation, whichever is later.
func spansAWeek(in *analyze.Input) bool {
	start := in.WindowStart
	if in.HistoryStart.After(start) {
		start = in.HistoryStart
	}
	return !start.IsZero() && !start.AddDate(0, 0, weekDays).After(in.Now)
}

// offHoursBand completes "started ..." with the hours the off-hours share is counted against. They
// are assaio's own band and nobody's schedule, so no copy may call them working hours.
func offHoursBand() string { return "outside " + analyze.OrdinaryHours() + " or on weekends" }

// focusedLength is the published 95th percentile of focused time without its unit suffix, or ""
// when Work Rhythm withheld the read or has no such figure.
func focusedLength(v verdicts) string {
	r, ok := v["rhythm"]
	if !ok || r.ReadWithheld() {
		return ""
	}
	value := v.value("rhythm", "focused time per session")
	if value == "—" {
		return ""
	}
	return strings.TrimSuffix(value, " p95")
}

// focusedLine states that percentile as one: the longest session is a different figure. Only some
// sources record focused time, so it names no share of the sessions counted.
func focusedLine(f *facts) string {
	if f.focusedP95 == "" {
		return ""
	}
	return "Focused time per session, where recorded: " + f.focusedP95 + " at the 95th percentile."
}
