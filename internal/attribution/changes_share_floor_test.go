package attribution

import (
	"slices"
	"strings"
	"testing"

	"github.com/assaio/assaio/internal/event"
)

// TestAShareIsStatedOnlyFromTheFloorUp: the counts and the confidence in them are the same on both
// sides of the floor; only the percentage waits for it.
func TestAShareIsStatedOnlyFromTheFloorUp(t *testing.T) {
	for _, tt := range []struct {
		name         string
		merged       int
		wantShare    bool
		text, absent string
	}{
		{"one", 1, false, "reviews: 1 of 1; numerator: 1; entire named merged PR denominator: 1;", "%"},
		{"one below the floor", minShareObservations - 1, false, "reviews: 1 of 4;", "%"},
		{"at the floor", minShareObservations, true, "reviews: 20.0%; numerator: 1; entire named merged PR denominator: 5;", "1 of 5"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := ChangesOf(mergedPRs(tt.merged))
			rate := c.Rates[0]
			if rate.Numerator == nil || *rate.Numerator != 1 || rate.Denominator != tt.merged || rate.Confidence != confidenceHigh {
				t.Fatalf("the counts are not stated: %+v", rate)
			}
			if (rate.Value != nil) != tt.wantShare || (rate.Reason == reasonTooFewForAShare) == tt.wantShare {
				t.Fatalf("share = %v with reason %q, want stated = %v", rate.Value, rate.Reason, tt.wantShare)
			}
			var out strings.Builder
			if err := renderDeliveryRates(&out, c); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), tt.text) || strings.Contains(out.String(), tt.absent) {
				t.Errorf("text wants %q and not %q:\n%s", tt.text, tt.absent, out.String())
			}
			if says := strings.Contains(out.String(), "Fewer than 5 named merged pull requests"); says == tt.wantShare {
				t.Errorf("the reason for no percentage is printed = %v:\n%s", says, out.String())
			}
		})
	}
}

// mergedPRs is n merged pull requests, the first with changes requested, and the results naming them.
func mergedPRs(n int) (*PullRequests, []Result, string) {
	prs := &PullRequests{}
	numbers := make([]int64, 0, n)
	for i := range n {
		number, state := int64(i+1), "approved"
		if i == 0 {
			state = "changes_requested"
		}
		one := reviewedPR(number, reviewEvent(number, "PRR_"+string(rune('a'+i)), state, hashOf("a"), epoch))
		prs.Requests, prs.Reviews = slices.Concat(prs.Requests, one.Requests), slices.Concat[[]event.Event](prs.Reviews, one.Reviews)
		numbers = append(numbers, number)
	}
	return prs, namesPR(numbers...), "gh"
}
