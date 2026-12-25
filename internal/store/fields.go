package store

import "github.com/assaio/assaio/internal/usage"

// claudeCodeTool is the one source whose turns several files can carry under one key.
const claudeCodeTool = "claude-code"

// CarriedBySeveralFiles reports whether several files of tool can carry one turn under one key.
// Only a pass over all of them may lower what is stored for such a source; for every other
// source a re-read of the one file is its own answer, and LocalRun.answers tells a copy from it.
func CarriedBySeveralFiles(tool string) bool { return tool == claudeCodeTool }

// fieldSet is a set of the columns a restate treats as one answer each.
type fieldSet uint16

const (
	fieldCounters fieldSet = 1 << iota
	fieldTS
	fieldModel
	fieldProject
	fieldRepo
	fieldEntrypoint
	fieldBranch
	fieldSkill
	fieldAgent
	fieldMissReason
	// fieldInserted is not a column: it marks a turn whose row the pass itself created.
	fieldInserted
	// fieldSettled is not a column either: a file of the pass has stated the turn's counters
	// for good (LocalRun.answers).
	fieldSettled
	// fieldWithheld is not a column either: another reading speaks for the counters.
	fieldWithheld
)

func (f fieldSet) has(field fieldSet) bool { return f&field != 0 }

// statedFields is what r has an answer for. The counters always are one; a blank name is not, nor
// is a project guessed from a directory that no longer exists. A Claude Code time never replaces a
// stored one (restateActivitySQL).
func statedFields(r *usage.Record) fieldSet {
	f := fieldCounters
	for _, name := range []struct {
		stated bool
		field  fieldSet
	}{
		{r.Tool != claudeCodeTool, fieldTS},
		{r.Model != "", fieldModel},
		{r.Project != "" && !r.ProjectGuessed, fieldProject},
		{r.RepoKey != "" && r.Project != "" && !r.ProjectGuessed, fieldRepo},
		{r.Entrypoint != "", fieldEntrypoint},
		{r.GitBranch != "", fieldBranch},
		{r.Skill != "", fieldSkill},
		{r.Agent != "", fieldAgent},
		{r.CacheMissReason != "", fieldMissReason},
	} {
		if name.stated {
			f |= name.field
		}
	}
	return f
}
