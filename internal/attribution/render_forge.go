package attribution

import (
	"fmt"
	"io"
)

// renderForge states what forge detection saw, always -- a reader has to be able to tell "no
// forge commit" from "a forge this build does not recognise" -- and, when it recognised anything,
// what coverage means on such history.
func renderForge(w io.Writer, f *Forge) error {
	if !f.Recognised() {
		_, err := fmt.Fprintf(w,
			"  forge (%s only): none recognised; merges by other forges are judged as local commits\n", f.Detection)
		return err
	}
	if _, err := fmt.Fprintf(w,
		"  forge (%s only): %d landed · %d rebased · %d merge commit(s) excluded · %d session(s) unmatched with a later landing beyond their following window\n",
		f.Detection, f.LandedCommits, f.RebasedCommits, f.MergeCommits, f.LaterLanding); err != nil {
		return err
	}
	_, err := fmt.Fprintln(w, "  On forge-merged history, coverage measures what commit timing can link, not what shipped.")
	return err
}
