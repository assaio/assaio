package ingest

import (
	"context"
	"time"

	"github.com/assaio/assaio/internal/store"
)

// Result summarizes one tool's ingest pass: files discovered, files left unparsed because
// this build already read them unchanged (Unchanged), records parsed from the rest,
// records actually inserted (new rows, post-dedupe), lines skipped within otherwise-
// parsed files, files that failed outright or midway through (Failed), and how many of
// the parsed records carried no tokens at all (ZeroToken, the format-drift canary's
// input). A file that fails midway still contributes whatever it yielded before the
// failure to Records/Inserted/Skipped -- skip-and-count, never discard-on-error (see
// ingestParsed).
type Result struct {
	Tool                                                 string
	Files, Unchanged, Records, Inserted, Skipped, Failed int
	ZeroToken                                            int
	// Steps is how many new step rows this source contributed: the session as a sequence
	// rather than a total. 0 for a source that emits no timeline, which the depth matrix
	// declares rather than leaving as a bare zero.
	Steps int
	// PrunedSteps is how many stored steps this run dropped for being past the horizon. A
	// deletion nobody counts is the silent loss the whole skip-and-count policy exists against,
	// and this one is assaio deleting the user's history on its own initiative.
	PrunedSteps int64
	// HorizonSteps is how many steps this run read and did not store, for being older than the
	// horizon before they ever reached the store. Counted for the same reason PrunedSteps is,
	// one moment earlier: the first run on a source that gains a sequence reading reads a whole
	// history and keeps the horizon's worth of it, and evidence dropped in silence is the thing
	// skip-and-count exists to prevent. It is not Skipped -- nothing failed to be read.
	HorizonSteps int64
	// Lowered is how many stored rows this run left with a lower figure. Counters are replaced so a
	// corrected attribution rule can reach history and so activity can move to the turn that closed
	// after it, which means the store cannot tell either from a parser regression erasing evidence --
	// so the count is reported rather than left to be inferred from a figure that quietly shrank.
	Lowered int
	// Identity is what this run's re-reads replaced in stored identity columns, or declined to
	// report, for the same reason Lowered is counted.
	Identity store.IdentityChanges
	// StepsChanged is how many stored steps this run left with a different time, kind, position,
	// target or model.
	StepsChanged int
	// Blocker is the input that kept this pass from being a rebuild when it was meant as one: one
	// outside the roots searched that is still on disk, or one that would not open. Empty when the
	// pass rebuilt, when it was never meant to, and for a source whose turns
	// belong to one file each, whose rebuild settles what it can read whatever blocks it.
	Blocker string
	// horizon is the oldest step this run keeps; steps older are never inserted. Unexported:
	// it is an input to the pass, not part of what the pass reports.
	horizon time.Time
	// run writes this pass's records and steps and knows which several of its files repeat.
	// Unexported and an input like horizon; startResult sets both.
	run *store.LocalRun
	// readBefore holds the inputs of this source with a record of a read, from any build.
	readBefore map[string]bool
}

// startResult begins one source's pass over inputs. The kind of pass is settled here, before the
// first is parsed, because it decides what every one of them may change.
func startResult(ctx context.Context, st *store.Store, sk *skipper, tool string, inputs []input, horizon time.Time) (Result, error) {
	res := Result{Tool: tool, Files: len(inputs), horizon: horizon}
	rebuild, blocker, err := sk.startsRebuild(ctx, st, tool, inputs)
	if err != nil {
		return res, err
	}
	if store.CarriedBySeveralFiles(tool) {
		res.Blocker = blocker
	}
	// A blocked rebuild still reads every file it was given, which settles a source whose turns
	// belong to one file each: a corrected rule has to reach the last turn of every log too.
	rebuild = rebuild || (blocker != "" && !store.CarriedBySeveralFiles(tool))
	// It reads a file whatever its watermark says and can lower a row from it. A watermark left
	// standing would make the next pass skip a file whose read stopped part way.
	if rebuild {
		if err := sk.forget(ctx, st, inputs); err != nil {
			return res, err
		}
	}
	known, err := st.IngestPaths(ctx, tool)
	if err != nil {
		return res, err
	}
	res.readBefore = make(map[string]bool, len(known))
	for _, path := range known {
		res.readBefore[path] = true
	}
	res.run = st.NewLocalRun(rebuild)
	return res, nil
}

// settle reads what the finished pass changed on rows stored before it.
func (r *Result) settle(ctx context.Context) error {
	w, err := r.run.Restated(ctx)
	if err != nil {
		return err
	}
	r.Lowered, r.Identity = w.Lowered, w.Identity
	r.StepsChanged, err = r.run.StepsChanged(ctx)
	return err
}
