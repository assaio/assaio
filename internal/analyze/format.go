package analyze

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/assaio/assaio/internal/report"
)

// noDataRead is the shared Read for a validator whose window had no data to analyze.
var noDataRead = Read{Key: "neutral", Label: "—"}

// ReadWithheld reports whether the verdict made no read -- the window held too little, or the
// setting it compares against is unset -- so a surface quoting one of its figures on its own
// knows no read stands behind it, and a gauge has no position to draw.
func (r *Result) ReadWithheld() bool { return r.Read == noDataRead || r.Read == planUnsetRead }

// noData ends a verdict whose window held none of what it needs: the neutral read, the
// neutral gauge, the takeaway saying so, and a basis of zero stated in the metric's own
// unit. Stating the unit is the part that matters -- a basis left unsaid means something
// else entirely (see Confidence.insufficientReason).
func (r *Result) noData(unit, takeaway string) {
	r.Read = noDataRead
	r.Purity = neutralPurity
	r.restsOn(0, unit)
	r.Takeaway = takeaway
}

// uncounted ends a verdict over tokens in a window whose sources keep no token counter, and reports
// whether it did. Such a window had usage nobody measured: "No usage" or a basis of zero active days
// would deny it.
func (r *Result) uncounted(in *Input, unit, takeaway string) bool {
	if len(in.Usage) == 0 || report.AnyCounted(in.Usage) {
		return false
	}
	r.noData(unit, takeaway)
	r.Caveats = uncountedCaveats(tokensByTool(in.Usage))
	return true
}

// readFor returns the favorable Read (Key "good", favorableLabel upper-cased) when ok,
// else the shared "WATCH" fallback (Key "watch") every validator uses for its
// non-favorable state.
func readFor(ok bool, favorableLabel string) Read {
	if ok {
		return Read{Key: "good", Label: strings.ToUpper(favorableLabel)}
	}
	return Read{Key: "watch", Label: "WATCH"}
}

// RenderResultText writes r as the CLI's clean text block: a header line, a "? "
// how-to-read line, each Figure, each Bar (or an honest "none in this window" when Bars
// was populated but empty), any caveats, and the takeaway. Every validator renders
// through this one function, so the text report and a future HTML dashboard read the
// same Result the same way.
//
//nolint:gocritic // Result is caller-constructed and rendered once per validator per CLI run; by-value matches Validator.Analyze's own return and keeps this the simple entry point it flows into directly.
func RenderResultText(w io.Writer, r Result) error {
	if _, err := fmt.Fprintf(w, "%s · %s  [%s]  (%s)\n",
		strings.ToUpper(r.Name), r.Title, r.Read.Label, r.Layer); err != nil {
		return err
	}
	if r.HowToRead != "" {
		if _, err := fmt.Fprintf(w, "  ? %s\n", r.HowToRead); err != nil {
			return err
		}
	}
	for _, f := range r.Figures {
		if err := writeFigure(w, f); err != nil {
			return err
		}
	}
	if err := writeBars(w, r.Bars); err != nil {
		return err
	}
	for _, c := range r.Caveats {
		if _, err := fmt.Fprintf(w, "  %s\n", c); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(w, "  Confidence: %s\n", ConfidenceSummary(&r.Confidence)); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "  Takeaway: %s\n", r.Takeaway); err != nil {
		return err
	}
	_, err := fmt.Fprintln(w)
	return err
}

// writeFigure writes one stat line: "  label: value" plus an optional "(note)".
func writeFigure(w io.Writer, f Figure) error {
	if f.Note == "" {
		_, err := fmt.Fprintf(w, "  %s: %s\n", f.Label, f.Value)
		return err
	}
	_, err := fmt.Fprintf(w, "  %s: %s (%s)\n", f.Label, f.Value, f.Note)
	return err
}

// barWidth is the textual bar's full-scale character count.
const barWidth = 20

// writeBars writes each Bar as "  label: value  [####----]". bars == nil means the
// Result carries no Bars section at all, so nothing is written; a non-nil empty bars
// (a section that legitimately has no rows right now) prints an honest one-liner instead
// of silently showing nothing.
func writeBars(w io.Writer, bars []Bar) error {
	if bars == nil {
		return nil
	}
	if len(bars) == 0 {
		_, err := fmt.Fprintln(w, "  (none in this window)")
		return err
	}
	for _, b := range bars {
		if err := writeBar(w, b); err != nil {
			return err
		}
	}
	return nil
}

func writeBar(w io.Writer, b Bar) error {
	filled := int(b.Frac*barWidth + 0.5)
	if filled > barWidth {
		filled = barWidth
	} else if filled < 0 {
		filled = 0
	}
	bar := strings.Repeat("#", filled) + strings.Repeat("-", barWidth-filled)
	_, err := fmt.Fprintf(w, "  %s: %s  [%s]\n", b.Label, b.Value, bar)
	return err
}

// perActiveDay divides n by days to one decimal place, "—" when days is zero.
func perActiveDay(n, days int64) string {
	if days == 0 {
		return "—"
	}
	return strconv.FormatFloat(float64(n)/float64(days), 'f', 1, 64)
}

// groupLabel substitutes "(unknown)" for an empty group name, mirroring the status
// dashboard's convention for an unset dimension value.
func groupLabel(name string) string {
	if name == "" {
		return "(unknown)"
	}
	return name
}

// fracOf divides n by maxN as a 0..1 Bar.Frac, 0 when maxN is zero.
func fracOf(n, maxN int64) float64 {
	if maxN == 0 {
		return 0
	}
	return float64(n) / float64(maxN)
}

// percentileAt returns the p-quantile (p in 0..1) of sorted, ascending. The interpolation
// itself is report.Percentile's, so a figure computed here and one in a session summary are
// the same method rather than two that merely claim to be; only the 0..1 spelling differs,
// which is how a validator says "p95" without a stray hundred in the call.
func percentileAt(sorted []float64, p float64) float64 {
	return report.Percentile(sorted, clamp01(p)*100)
}

// medianAt50 returns the median of sorted (ascending).
func medianAt50(sorted []float64) float64 { return percentileAt(sorted, 0.5) }

// neutralPurity is the purity of a result with no verdict to take one from. Half is the only
// honest number: an empty bar reads as a bad result and a full one as a good one, and a
// withheld verdict is neither. A renderer that can leave the gauge out does (ReadWithheld).
const neutralPurity = 0.5

// clamp01 constrains x to [0,1], the valid range for Result.Purity.
func clamp01(x float64) float64 {
	switch {
	case x < 0:
		return 0
	case x > 1:
		return 1
	default:
		return x
	}
}
