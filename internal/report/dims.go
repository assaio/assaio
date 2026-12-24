package report

import (
	"fmt"
	"slices"
	"strings"

	"github.com/assaio/assaio/internal/label"
)

// validDims are the dimensions Aggregate accepts for --by, in canonical order. The three
// annotation axes only carry a value when the caller read usage through
// store.UsageByLabel; see usageForDim in internal/cli.
var validDims = []string{
	"day", "project", "tool", "model", "entrypoint",
	label.Task, label.Outcome, label.Difficulty,
}

// refusedDims are dimensions this tool will not group by, each with the reason. Grouping by
// member is the per-named-individual ranking BACKLOG.md's Refusals rule out, on every format;
// the dashboard removed the same figure in v0.14 (B141).
var refusedDims = map[string]string{
	"member": "assaio does not rank named individuals by output or spend, and a pseudonym is not " +
		"anonymous to a colleague who knows the roster. For how far AI use has spread across a team, " +
		"the dashboard's team panel shows per-member engagement and the team's own totals",
}

// DimError reports why by cannot be grouped on, or nil when it can. Refusals are separated
// from typos because they are different answers: one is a dimension that does not exist, the
// other is one that does and will not be printed.
func DimError(by string) error {
	if reason, refused := refusedDims[by]; refused {
		return fmt.Errorf("--by %s is not available: %s", by, reason)
	}
	if !slices.Contains(validDims, by) {
		return fmt.Errorf("unknown dimension %q (want one of %s)", by, strings.Join(validDims, ", "))
	}
	return nil
}

// dimValue returns r's value for one of validDims.
func dimValue(r *Row, by string) string {
	switch by {
	case "day":
		return r.Day
	case "project":
		return r.Project
	case "tool":
		return r.Tool
	case "model":
		return r.Model
	case "entrypoint":
		return r.Entrypoint
	case label.Task:
		return orUnlabeled(r.Task)
	case label.Outcome:
		return orUnlabeled(r.Outcome)
	case label.Difficulty:
		return orUnlabeled(r.Difficulty)
	default:
		return ""
	}
}

// orUnlabeled names the group usage from a session nobody marked belongs to. It is a real
// group with a real name, never an omitted row: most usage is unannotated, and hiding it
// would present a slice of the window as the whole of it.
func orUnlabeled(v string) string {
	if v == "" {
		return label.Unlabeled
	}
	return v
}

// IsLabelDim reports whether by groups on a session annotation, which is what tells a
// caller to read usage through store.UsageByLabel rather than store.Usage.
func IsLabelDim(by string) bool {
	return by == label.Task || by == label.Outcome || by == label.Difficulty
}
