package analyze

import (
	"regexp"
	"strings"
	"testing"
)

// A result is read by someone with no access to this project's backlog or plans, so its text names
// no backlog id and promises no later stage.
func TestNoResultQuotesTheBacklogOrPromisesAStage(t *testing.T) {
	id := regexp.MustCompile(`\bB[0-9]{2,}\b`)
	in := adoptionWindow([]string{"web", "api"}, 1000, 4000)
	in.PlanMonthlyCost = 200
	for _, v := range Validators() {
		r := Evaluate(v, &in)
		text := strings.Join(append([]string{r.Describe, r.HowToRead, r.Takeaway, figureNotes(r.Figures)}, r.Caveats...), "\n")
		if found := id.FindString(text); found != "" {
			t.Errorf("%s quotes %s", r.Name, found)
		}
		if strings.Contains(text, "server stage") {
			t.Errorf("%s promises a later stage:\n%s", r.Name, text)
		}
	}
}
