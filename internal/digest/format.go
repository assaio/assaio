package digest

import (
	"fmt"

	"github.com/assaio/assaio/internal/humanize"
)

// movement renders a mover's change. Only a name missing from one run is new or gone: one that
// ran in both and measured zero in either is still active.
func movement(m Mover) string {
	switch {
	case m.WasUnmeasured || m.NowUnmeasured:
		return "—"
	case m.Appeared:
		return "new"
	case m.Vanished:
		return "gone"
	default:
		return relative(m.Was, m.Now)
	}
}

// relative renders a movement as both its direction and its size. A previous value of zero has
// no percentage, so it is named as the start rather than reported as an infinite rise.
func relative(was, now int64) string { return relativeFloat(float64(was), float64(now)) }

func relativeFloat(was, now float64) string {
	switch {
	case was == 0 && now == 0:
		return "—"
	case was == 0:
		return "up from 0"
	}
	return fmt.Sprintf("%+.0f%%", 100*(now-was)/was)
}

func money(v *float64) string {
	if v == nil {
		return "—"
	}
	return humanize.USDCompact(*v)
}

// measured renders a total, or a dash when no source behind it counts what it totals.
func measured(capable bool, n int64) string {
	if !capable {
		return "—"
	}
	return humanize.Count(n)
}

// measuredChange withholds the movement when either side could not be measured: a change
// between two figures, one of which is an absence, is not a change.
func measuredChange(wasCapable, nowCapable bool, was, now int64) string {
	if !wasCapable || !nowCapable {
		return "—"
	}
	return relative(was, now)
}
