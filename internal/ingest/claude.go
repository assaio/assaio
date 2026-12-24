package ingest

import (
	"context"
	"slices"
	"time"

	"github.com/assaio/assaio/internal/parser/claude"
	"github.com/assaio/assaio/internal/store"
)

// ingestClaude parses and inserts every Claude transcript, both top-level and sub-agent.
// A sub-agent's own file is the authoritative record of its per-turn usage; the parent
// transcript's completed-sub-agent aggregate is only a last-turn summary (and is missing
// entirely for background/async Tasks), so any parent aggregate whose sub-agent's turns are
// stored is suppressed to avoid double-counting. The sub-agent files go first because only
// reading them shows whether they hold those turns: a file that is empty or unreadable holds
// nothing, and its aggregate is then the only record of the run. cache memoizes project
// resolution across files.
func ingestClaude(ctx context.Context, st *store.Store, sk *skipper, mainFiles, subFiles []string, cache *projectCache, horizon time.Time) (Result, error) {
	covered, err := st.CoveredAgents(ctx, claudeTool)
	if err != nil {
		return Result{Tool: claudeTool}, err
	}
	subInputs := signAll(subFiles, claudeTool, fileInput)
	mainInputs := signAll(mainFiles, claudeTool, fileInput)
	res, err := startResult(ctx, st, sk, claudeTool, slices.Concat(subInputs, mainInputs), horizon)
	if err != nil {
		return res, err
	}
	if err := ingestSubagents(ctx, st, sk, &res, subInputs, cache, covered); err != nil {
		return res, err
	}
	for _, in := range mainInputs {
		err := ingestInput(ctx, sk, cache, &res, in, func() (parsed, error) {
			recs, steps, skipped, err := parseFile(in.path, claude.ParseAll)
			return parsed{Records: claude.SuppressCovered(recs, covered), Steps: steps, Skipped: skipped}, err
		})
		if err != nil {
			return res, err
		}
	}
	err = res.settle(ctx)
	return res, err
}
