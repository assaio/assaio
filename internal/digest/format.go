package digest

import (
	"fmt"
	"math"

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

// relativeFloat never rounds a change to nothing: only equal values print "0%", and a change
// too small to round to a whole percent keeps its direction as "<1%".
func relativeFloat(was, now float64) string {
	switch {
	case was == 0 && now == 0:
		return "—"
	case was == 0:
		return "up from 0"
	case now == was:
		return "0%"
	}
	change := (now - was) / was
	pct := math.RoundToEven(100 * change)
	switch {
	case pct != 0:
		return fmt.Sprintf("%+.0f%%", pct)
	case change > 0:
		return "+" + humanize.Percent(change)
	}
	return "-" + humanize.Percent(-change)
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
