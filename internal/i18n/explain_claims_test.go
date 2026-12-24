package i18n

import (
	"strings"
	"testing"
)

// The pages of the metrics read over one population of sessions describe the whole rule: which
// sessions count, what stands in when no terminal session exists, and every kind left out.
func TestScopedPagesDescribeTheSessionScope(t *testing.T) {
	for _, name := range []string{"adoption", "context", "rhythm", "session-taxonomy", "turn-efficiency"} {
		page := strings.Join(strings.Fields(enExplain[name]), " ")
		for _, want := range []string{
			"recorded as run from a terminal", "a script or an SDK caller", "with a start this build does not recognize", "an editor, a desktop app or a script",
			"recorded under more than one start", "with no start this build could read", "With no terminal session", "cannot be told apart",
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: page does not say %q", name, want)
			}
		}
		for claim, why := range map[string]string{
			"a person ran":             "credits every counted session to a person",
			"some other way":           "claims an unrecognized start is not a script",
			"without a recorded start": "blames the source for a start the build may have failed to read",
		} {
			if strings.Contains(page, claim) {
				t.Errorf("%s: page %s", name, why)
			}
		}
	}
}

// The plan page describes how the figure is computed: per calendar day, at base rates, with the
// one-hour cache tier priced, and as a ratio rather than a return.
func TestSubscriptionPageDescribesItsArithmetic(t *testing.T) {
	page := strings.Join(strings.Fields(enExplain["subscription-fit"]), " ")
	for _, banned := range []string{"active-day pace", "flat per model", "cache-premium", "bargain", "paying off", "pays off"} {
		if strings.Contains(page, banned) {
			t.Errorf("page says %q", banned)
		}
	}
	for _, want := range []string{"calendar days", "priced at the base rate", "not a saving and not a return"} {
		if !strings.Contains(page, want) {
			t.Errorf("page does not say %q", want)
		}
	}
}

// TestNoTextJudgesHoursOrPromisesAStage: the rhythm page grades no schedule, no text promises what a
// later release would measure, and the pooled turns of the right-sizing page are all named.
func TestNoTextJudgesHoursOrPromisesAStage(t *testing.T) {
	flat := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	for _, banned := range []string{"conversation about workload", "capacity signal"} {
		if strings.Contains(flat(enExplain["rhythm"]), banned) {
			t.Errorf("rhythm: page says %q beside a metric that grades nothing", banned)
		}
	}
	texts := map[string]string{"QualityCaveat": enDashboard.QualityCaveat}
	for name, page := range enExplain {
		texts[name] = flat(page)
	}
	for name, text := range texts {
		if strings.Contains(text, "server stage") {
			t.Errorf("%s promises a later stage: %q", name, text)
		}
	}
	if want := "from scripts, and with a start that is not recorded or not one this build recognizes"; !strings.Contains(texts["model-right-sizing"], want) {
		t.Errorf("model-right-sizing: page does not say %q", want)
	}
}
