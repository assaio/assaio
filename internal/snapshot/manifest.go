package snapshot

import (
	"maps"
	"slices"

	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/report"
	"github.com/assaio/assaio/internal/signal"
	"github.com/assaio/assaio/internal/store"
)

// newManifest describes s. The counts are read off the records it carries, so the two cannot
// disagree.
func newManifest(s *Snapshot, o *Options) Manifest {
	m := Manifest{
		Type: "manifest", Schema: Schema, Scope: OneStore, Build: o.Build, GeneratedAt: stamp(o.Now),
		Window:    Window{Since: stamp(o.Since), Until: stamp(o.Now)},
		Grain:     "record",
		CostBasis: "api-equivalent-estimate",
		Semantics: Semantics{Snapshot: "full-window", Corrections: "replace"},
		Layers:    figureLayers(),
		Counts:    count(s.Usage),
		Steps:     StepScope{Included: o.Steps},
	}
	m.Counts.Sessions = len(s.Sessions)
	if o.Steps {
		m.Counts.Steps = new(len(s.Steps))
	}
	return m
}

func count(usage []Usage) Counts {
	c := Counts{Usage: len(usage)}
	for i := range usage {
		u := &usage[i]
		if !u.Cost.Priced {
			c.UnpricedUsage++
			c.UnpricedTokens += u.Tokens.billable()
		}
		if !report.CountsTokens(u.Tool, u.Tokens.billable()) {
			c.UntokenedUsage++
		}
		if !parser.Answers(u.Tool, parser.SignalLinesAdded) {
			c.LineBlindUsage++
		}
		switch u.Repository.Status {
		case Resolved:
			c.Repository.Resolved++
		case Ambiguous:
			c.Repository.Ambiguous++
		default:
			c.Repository.Unresolved++
		}
	}
	return c
}

// buildSources lists every tool with a record in the window or an ingest run on file. A tool
// with runs and no records is how a reader learns a source was read and yielded nothing.
func buildSources(usage []store.SnapshotRecord, lastRuns map[string]store.SourceRun) []Source {
	tools := map[string]struct{}{}
	for i := range usage {
		tools[usage[i].Tool] = struct{}{}
	}
	for tool := range lastRuns {
		tools[tool] = struct{}{}
	}
	out := make([]Source, 0, len(tools))
	for _, tool := range slices.Sorted(maps.Keys(tools)) {
		s := Source{Tool: tool, Answers: answersOf(tool)}
		if r, ok := lastRuns[tool]; ok {
			s.LastRun = runOf(&r)
		}
		if d, ok := parser.DepthOf(tool); ok {
			s.Tier = &d.Tier
		}
		out = append(out, s)
	}
	return out
}

// answersOf asks the registry about every declared signal, which also reaches the floor it
// assumes for a parser plugin.
func answersOf(tool string) []string {
	out := []string{}
	catalog := signal.Catalog()
	for i := range catalog {
		if parser.Answers(tool, catalog[i].ID) {
			out = append(out, catalog[i].ID)
		}
	}
	return out
}

func runOf(r *store.SourceRun) *Run {
	return &Run{
		RanAt: stamp(r.RanAt), Discovered: r.Discovered, Parsed: r.Parsed,
		Records: r.Records, Skipped: r.Skipped, ZeroToken: r.ZeroToken,
	}
}
