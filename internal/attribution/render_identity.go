package attribution

import (
	"fmt"
	"io"
)

// renderConfiguredIdentity states whether the configured identity was compared with the commits,
// always: a reader has to be able to tell "no commit under another identity" from "no identity to
// compare with".
func renderConfiguredIdentity(w io.Writer, id *ConfiguredIdentity) error {
	if id.Applied == nil {
		_, err := fmt.Fprintf(w, "  configured identity (%s): not applied. Author addresses are not compared. Other matching rules "+
			"still apply.\n"+
			"  Compare coverage only with a document from this same clone and identity setting.\n", id.Basis)
		return err
	}
	if _, err := fmt.Fprintf(w,
		"  configured identity (%s): applied · %d commit(s) GitHub landed under another address (authorship unknown, still candidates) · %d session(s) unmatched because only commits under other identities were in reach\n",
		id.Basis, id.Applied.UnknownCommits, id.Applied.OtherOnlySessions); err != nil {
		return err
	}
	_, err := fmt.Fprintln(w, "  Your own commits under a second address count as another identity. Use --no-identity to turn off "+
		"the comparison.\n"+
		"  Only GitHub's committer is recognised as a forge. A squash or merge another forge landed under "+
		"another address counts as another identity rather than unknown authorship.\n"+
		"  Coverage excludes commits under another identity. Compare it only with a document from this same "+
		"clone and identity setting.")
	return err
}

// identityNote is a candidate's place against the configured identity, empty when none was applied.
func identityNote(candidate *Candidate) string {
	if candidate.Identity == "" {
		return ""
	}
	return " · identity=" + candidate.Identity
}
