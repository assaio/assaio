package report

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	prettytable "github.com/jedib0t/go-pretty/v6/table"

	"github.com/assaio/assaio/internal/humanize"
)

// moverAbsenceNote explains the dash, which a reader of a movers table could otherwise take for
// "no change".
const moverAbsenceNote = "— marks a figure or change that was not measured; it is absent, not zero."

// RenderMovers writes the period-over-period top-movers table: each group's signed cost and
// AI-line change vs. the prior window of the same length, deltas first so the change leads.
func RenderMovers(w io.Writer, movers []MoverRow, by string, span PriorSpan) error {
	tw := prettytable.NewWriter()
	tw.SetOutputMirror(w)
	tw.AppendHeader(prettytable.Row{strings.ToUpper(by), "Δ COST $", "COST $ NOW", "Δ AI LINES", "AI LINES NOW"})
	tw.SetColumnConfigs(rightAlignFrom(1, 4))
	var now, prior Unpriced
	absent := false
	for i := range movers {
		m := &movers[i]
		tallyUnpriced(&now, &m.Now)
		tallyUnpriced(&prior, &m.Prior)
		absent = absent || m.DeltaCost == nil || m.Now.Cost == nil || m.DeltaLines == nil || m.Now.Lines == nil
		tw.AppendRow(moverTableRow(m))
	}
	tw.Render()
	notes := []string{span.Note()}
	if absent {
		notes = append(notes, moverAbsenceNote)
	}
	notes = append(notes, UnpricedDisclosure(worseWindow(&now, &prior)), effLayerNote, CostEstimateDisclosure)
	for _, note := range notes {
		if note == "" {
			continue
		}
		if _, err := fmt.Fprintln(w, note); err != nil {
			return err
		}
	}
	return nil
}

func moverTableRow(m *MoverRow) prettytable.Row {
	label := m.Group
	if label == "" {
		label = "(unknown)"
	}
	mark := ""
	if m.Now.HasUnpriced || m.Prior.HasUnpriced {
		mark = "*"
	}
	return prettytable.Row{
		label,
		cellOrDash(m.DeltaCost, signedFloat) + mark, cellOrDash(m.Now.Cost, humanize.USDCell) + mark,
		cellOrDash(m.DeltaLines, signedInt), cellOrDash(m.Now.Lines, plainInt),
	}
}

func cellOrDash[T int64 | float64](v *T, format func(T) string) string {
	if v == nil {
		return "—"
	}
	return format(*v)
}

func tallyUnpriced(u *Unpriced, s *MoverSide) {
	u.Tokens += s.UnpricedTokens
	u.Total += s.Tokens
	if s.HasUnpriced {
		u.Rows++
	}
	if s.Untokened {
		u.Untokened++
	}
}

// worseWindow picks the window whose cost is most blind, and names it. A comparison of two
// windows has two error bars and one footnote; reporting the smaller would tell the reader
// the marked figures are more complete than one of them is.
func worseWindow(now, prior *Unpriced) (*Unpriced, string) {
	if prior.Share() > now.Share() || now.Rows == 0 {
		return prior, "the prior window's tokens"
	}
	return now, "the recent window's tokens"
}

// signedFloat formats a cost delta with an explicit leading "+" for gains, so a rise reads
// distinctly from a fall at a glance.
func signedFloat(f float64) string {
	s := humanize.USDCell(f)
	if f > 0 {
		return "+" + s
	}
	return s
}

func signedInt(n int64) string {
	s := plainInt(n)
	if n > 0 {
		return "+" + s
	}
	return s
}

func plainInt(n int64) string { return strconv.FormatInt(n, 10) }
