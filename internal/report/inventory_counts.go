package report

import "strconv"

// ProjectCount renders the distinct projects, "—" when the window holds usage and none of it
// names a project: no source there recorded a working directory, which is not work in no project.
func (inv *Inventory) ProjectCount() string { return inv.named(inv.Projects) }

// ModelCount is ProjectCount for models, which a source with no model name leaves unanswered.
func (inv *Inventory) ModelCount() string { return inv.named(inv.Models) }

func (inv *Inventory) named(n int) string {
	if n == 0 && inv.Tools > 0 {
		return "—"
	}
	return strconv.Itoa(n)
}
