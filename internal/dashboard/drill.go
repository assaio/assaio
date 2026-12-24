package dashboard

import (
	"slices"
	"sort"

	"github.com/assaio/assaio/internal/analyze"
	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/pseudonym"
	"github.com/assaio/assaio/internal/report"
	"github.com/assaio/assaio/internal/store"
)

// ProjectDrill is the bounded "Assay · <project>" section: the top project by AI lines
// in the queried window, re-assayed on its own rows only, broken down by repository
// subpath.
type ProjectDrill struct {
	Name  string
	Lines int64
	// LinesMeasured is false when none of the project's sources records a changed line, which
	// makes Lines and every subpath's count an absence rather than a zero.
	LinesMeasured bool
	Sessions      int
	Verdicts      []analyze.Result
	Subpaths      []store.SubpathRow
}

// SubpathLinesMeasured reports whether a subpath's line count is a measurement: some source in it
// records lines, and a 0 is printed only when every source in it does. Beside a source that records
// none, a 0 cannot be told from an absence and is withheld.
func SubpathLinesMeasured(r store.SubpathRow) bool {
	recording, blind := 0, 0
	for _, tool := range r.Tools {
		if parser.RecordsLines(tool) {
			recording++
		} else {
			blind++
		}
	}
	return recording > 0 && (r.Lines != 0 || blind == 0)
}

// subpathLinesWithheld reports whether the table prints "—" for some subpath's lines, and so has to
// say what that means beside a total that may be a number.
func subpathLinesWithheld(rows []store.SubpathRow) bool {
	return slices.ContainsFunc(rows, func(r store.SubpathRow) bool { return !SubpathLinesMeasured(r) })
}

// TopProject returns the project with the most AI-added lines in usage, or "" when usage
// carries no named project. Deterministic: ties break on the lexicographically smaller
// name, never on Go's randomized map iteration order. Exported so the CLI can fetch its
// Store.Subpaths before calling Build, which re-derives the same name internally to
// scope Drill's own Verdicts.
func TopProject(usage []store.UsageRow) string {
	totals := make(map[string]int64)
	for i := range usage {
		if usage[i].Project == "" {
			continue
		}
		totals[usage[i].Project] += usage[i].LinesAdded
	}
	names := make([]string, 0, len(totals))
	for name := range totals {
		names = append(names, name)
	}
	sort.Strings(names)

	top := ""
	var max int64 = -1
	for _, name := range names {
		if totals[name] > max {
			max, top = totals[name], name
		}
	}
	return top
}

// buildDrill assembles the top project's drill-down, or nil when the window has no named
// project. subpaths must already be scoped by the caller to TopProject(in.Usage).
//
//nolint:gocritic // Input is a small value bundle threaded through the validator framework; buildDrill receives it the same way Build does.
func buildDrill(in analyze.Input, subpaths []store.SubpathRow, anonymize bool) *ProjectDrill {
	name := TopProject(in.Usage)
	if name == "" {
		return nil
	}

	scoped := analyze.BuildInput(
		filterUsageByProject(in.Usage, name),
		filterSessionsByProject(in.Sessions, name),
		in.Prices, in.Now, in.Recent,
		// The store has no project-scoped delegation query today, so the drill's
		// model-fit verdict reports the same global sub-agent delegation share as the
		// top-level one -- a known, documented approximation, not a per-project figure.
		in.Delegation,
	)
	scoped.WindowStart = in.WindowStart
	scoped.Ingested, scoped.ParsedBy = in.Ingested, in.ParsedBy
	// The horizon is the store's, not this project's slice of it.
	scoped.HistoryStart = in.HistoryStart
	// The sequences follow the sessions, or a detector would print the whole window's finding
	// inside a panel headed by one project's name.
	scoped.Trace = in.Trace.ForSessions(scoped.Sessions)
	verdicts := runProjectValidators(&scoped)
	if anonymize {
		anonymizeVerdicts(verdicts)
	}

	if anonymize {
		name = pseudonym.For(analyze.PseudonymProject, name)
		subpaths = pseudonymizeSubpaths(subpaths)
	}
	return &ProjectDrill{
		Name: name, Lines: scoped.Totals.Lines, Sessions: len(scoped.Sessions),
		LinesMeasured: report.AnySourceAnswers(scoped.Usage, parser.SignalLinesAdded),
		Verdicts:      verdicts, Subpaths: subpaths,
	}
}

// pseudonymizeSubpaths returns a copy of rows with each non-empty Subpath replaced by a
// stable pseudonym, so an anonymized dashboard's drill table never leaks a real
// repository path (e.g. "apps/mobile", or an internal product/client name) beside a
// pseudonymized project. The empty (repository-root) subpath is left as-is: it carries no
// name to leak and renders as the "(root)" row.
func pseudonymizeSubpaths(rows []store.SubpathRow) []store.SubpathRow {
	out := make([]store.SubpathRow, len(rows))
	for i := range rows {
		out[i] = rows[i]
		if rows[i].Subpath != "" {
			out[i].Subpath = pseudonym.For("subpath", rows[i].Subpath)
		}
	}
	return out
}

func filterUsageByProject(rows []store.UsageRow, project string) []store.UsageRow {
	out := make([]store.UsageRow, 0, len(rows))
	for i := range rows {
		if rows[i].Project == project {
			out = append(out, rows[i])
		}
	}
	return out
}

func filterSessionsByProject(rows []store.SessionRow, project string) []store.SessionRow {
	out := make([]store.SessionRow, 0, len(rows))
	for i := range rows {
		if rows[i].Project == project {
			out = append(out, rows[i])
		}
	}
	return out
}
