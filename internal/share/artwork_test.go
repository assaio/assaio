package share

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/assaio/assaio/internal/analyze"
	"github.com/assaio/assaio/internal/store"
)

// The three places share.html.tmpl sizes an axis row from: the size it measures the value at and
// the gap it leaves before the label, the size it draws the value at, and the floor atFit shrinks
// a label to. ts() scales with the frame.
var (
	axisMeasure = regexp.MustCompile(`font\(((?:ts\()?\d+\)? \* k), 400\); const avw = mw\(ax\.Value\);\s+` +
		`atFit\(ax\.Left \+ ' — ' \+ ax\.Right, .*?, COLW - avw - ((?:ts\()?\d+\)? \* k),`)
	axisDraw   = regexp.MustCompile(`at\(ax\.Value, .*?, ((?:ts\()?\d+\)? \* k), 400, 'right'\)`)
	labelFloor = regexp.MustCompile(`for \(; s > (\d+); s -= 1\) \{ font\(s, weight\); if \(mw\(t\) <= maxw\) break; \}`)
	scaledSize = regexp.MustCompile(`^(ts\()?(\d+)\)? \* k$`)
)

// frameSize resolves a size expression of the template for a frame whose ts() multiplies by scale.
func frameSize(t *testing.T, expr string, scale float64) float64 {
	t.Helper()
	m := scaledSize.FindStringSubmatch(expr)
	if m == nil {
		t.Fatalf("size %q is not one this test can read", expr)
	}
	size, err := strconv.ParseFloat(m[2], 64)
	if err != nil {
		t.Fatal(err)
	}
	if m[1] != "" {
		size *= scale
	}
	return size
}

// TestTheWidestAxisValueFitsBesideItsLabel: the value is drawn at one size, whatever its length, and
// the label shrinks into the room left, but never below the floor of atFit.
func TestTheWidestAxisValueFitsBesideItsLabel(t *testing.T) {
	const (
		column  = 944.0 // COLW
		advance = 0.62  // widest character of the font stack, in ems
	)
	measure, draw := axisMeasure.FindStringSubmatch(templateSource), axisDraw.FindStringSubmatch(templateSource)
	floorAt := labelFloor.FindStringSubmatch(templateSource)
	if measure == nil || draw == nil || floorAt == nil {
		t.Fatal("the template no longer sizes an axis row the way this test reads it")
	}
	if measure[1] != draw[1] {
		t.Fatalf("the axis value is measured at %q and drawn at %q", measure[1], draw[1])
	}
	floor, err := strconv.ParseFloat(floorAt[1], 64)
	if err != nil {
		t.Fatal(err)
	}
	full := num{v: 100, ok: true, s: "100%"}
	f := facts{
		scope:   analyze.ScopeSessions([]store.SessionRow{{Entrypoint: "cli"}}),
		premium: full, conversational: full, delegation: full, offHours: full, rework: full,
	}
	for _, frame := range []struct {
		name  string
		scale float64
	}{{"1:1", 1}, {"9:16", 1.35}} {
		valueSize, gap := frameSize(t, draw[1], frame.scale), frameSize(t, measure[2], frame.scale)
		for i := range axes {
			value, label := axes[i].value(&f), axes[i].left+" — "+axes[i].right
			width := float64(runeLen(value))*valueSize*advance + gap + float64(runeLen(label))*floor*advance
			if width > column {
				t.Errorf("%s: %q beside %q needs %.0f of %.0f", frame.name, value, label, width, column)
			}
		}
	}
}
