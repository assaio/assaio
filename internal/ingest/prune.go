package ingest

import (
	"context"
	"path/filepath"

	"github.com/assaio/assaio/internal/drift"
	"github.com/assaio/assaio/internal/store"
)

// pathSet collects everything one source discovered this pass, the set its per-input state
// is trimmed back to.
func pathSet(groups ...[]string) map[string]bool {
	out := make(map[string]bool)
	for _, g := range groups {
		for _, p := range g {
			out[p] = true
		}
	}
	return out
}

// discovery is what one source's pass looked at: the roots it searched and every path found there.
type discovery struct {
	roots []string
	paths map[string]bool
}

// covers reports whether path lies under a root this pass searched.
func (d *discovery) covers(path string) bool {
	for _, root := range d.roots {
		rel, err := filepath.Rel(root, path)
		if err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

// pruneVanished drops per-input state for files that are no longer on disk. Every vendor
// rotates its own logs, so without this the table would hold a row for every transcript
// ever seen and grow with install age rather than with what is actually there.
//
// A source whose discovery canary fired is skipped. "The files are gone" and "we stopped
// being able to find them" are indistinguishable from here, and discarding the state
// during exactly the failure being diagnosed would destroy the evidence and force a full
// re-parse once the root comes back.
//
// Only state under the roots this pass searched is judged. A root can move with the environment
// (CLAUDE_CONFIG_DIR set in a shell and not in cron), and a pass over one says nothing about the
// files under the other; dropping their state would re-read them all on the next pass, which also
// brings back what a time-scoped clear pruned, and would hide from startsRebuild that they exist.
// State another build left there no longer spares a read, so it stays only while its file does.
func pruneVanished(ctx context.Context, st *store.Store, seen map[string]discovery) error {
	history, err := st.SourceHistory(ctx)
	if err != nil {
		return err
	}
	known, err := st.IngestState(ctx, buildIdentity())
	if err != nil {
		return err
	}
	for tool, found := range seen {
		if lostDiscovery(history[tool]) {
			continue
		}
		recorded, err := st.IngestPaths(ctx, tool)
		if err != nil {
			return err
		}
		for _, path := range recorded {
			if _, current := known[path]; !found.covers(path) && (current || onDisk(path)) {
				found.paths[path] = true
			}
		}
		if _, err := st.PruneIngestState(ctx, tool, found.paths); err != nil {
			return err
		}
	}
	return nil
}

// lostDiscovery reports whether this source's most recent pass found substantially fewer
// inputs than its history says it should.
func lostDiscovery(runs []store.SourceRun) bool {
	for _, w := range drift.Evaluate(runs) {
		if w.Canary == drift.Discovery {
			return true
		}
	}
	return false
}
