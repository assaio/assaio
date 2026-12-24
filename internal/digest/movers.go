package digest

import (
	"fmt"
	"strings"

	"github.com/assaio/assaio/internal/humanize"
)

// moverSection lists what moved by weight. A row with a side nothing measured has no change to
// read, which is not a change of nothing, so those are counted apart from the rows that held.
func moverSection(title, weight string, movers []Mover) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### %s\n\n", title)
	moved, unread := splitMovers(movers)
	switch {
	case len(moved) > 0:
		writeMoved(&b, moved)
	case unread > 0 && unread == len(movers):
		fmt.Fprintf(&b, "— No row can be compared: %s.\n\n", unreadReason(weight))
		return b.String()
	case unread > 0:
		b.WriteString("Nothing that was measured in both runs moved.\n")
	default:
		b.WriteString("Nothing moved.\n")
	}
	if unread > 0 {
		fmt.Fprintf(&b, "\n%s left out: %s.\n", humanize.Int(int64(unread)), unreadReason(weight))
	}
	b.WriteString("\n")
	return b.String()
}

func unreadReason(weight string) string {
	return "in one or both runs, no source for that model or project records " + weight
}

// splitMovers keeps the rows whose weight changed and counts the ones left with no change to state
// because a side of them was not measured.
func splitMovers(movers []Mover) (moved []Mover, unread int) {
	for _, m := range movers {
		switch {
		case m.Delta() != 0:
			moved = append(moved, m)
		case m.WasUnmeasured || m.NowUnmeasured:
			unread++
		}
	}
	return moved, unread
}

func writeMoved(b *strings.Builder, moved []Mover) {
	b.WriteString("| | previous | now | change |\n|---|---:|---:|---:|\n")
	for i, m := range moved {
		if i == moversShown {
			fmt.Fprintf(b, "\n%s more moved, not shown.\n", humanize.Int(int64(len(moved)-moversShown)))
			break
		}
		fmt.Fprintf(b, "| %s%s | %s | %s | %s |\n", m.Name, mark(m),
			measured(!m.WasUnmeasured, m.Was), measured(!m.NowUnmeasured, m.Now), movement(m))
	}
}

// mark names the two movements a percentage cannot describe: something that was not there
// before, and something that stopped appearing entirely.
func mark(m Mover) string {
	switch {
	case m.Appeared:
		return " *(new)*"
	case m.Vanished:
		return " *(gone)*"
	default:
		return ""
	}
}
