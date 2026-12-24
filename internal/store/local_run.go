package store

import (
	"context"
	"hash/maphash"

	"github.com/assaio/assaio/internal/usage"
)

// LocalRun inserts the records of every file one ingest pass over a source reads, and decides what
// each may change on a row that is already stored. The first offer of a turn replaces what is stored,
// names, time and counters together, which is how a corrected rule lowers a figure. Every later offer
// of the pass merges, so the row ends at the largest figure offered whatever order the files come in.
//
// Claude Code is the exception, because several transcripts can carry one of its turns: a forked,
// resumed or sub-agent transcript repeats a response of its origin and can stop before the result
// that counts its lines, and nothing in a record says which carrier it came from. So there the kind
// of pass decides, which the caller settles (startsRebuild in internal/ingest):
//
//   - a rebuild is meant to settle the source again and reads every file it has, so its first offer
//     replaces like any other source's;
//   - any other pass may miss a carrier, so every offer merges: no counter is lowered, and a corrected
//     name waits for a rebuild too.
//
// Every other source's key belongs to one file, so a re-read is that file's own answer in any pass.
// Its counters have to be replaced together: a call classed differently moves between two purpose
// columns, and activity after the last closed turn of a growing file moves to the turn that closes
// next. Merging column by column would keep both places and count it twice.
//
// That premise stops at a copy: the same log under a second root is a second file with the same
// keys. A pass that reads only a shorter copy lowers the row to it, and stays there until a pass
// reads both, which settles the row at the larger figures.
//
// A rebuild of Claude Code that stops part way can leave a row at a cut copy's figure. Its caller
// forgets the watermarks of its files before the first write, so the next pass reads them and raises
// the row again. The limit that remains is a transcript that is gone: a rebuild lowers a turn whose
// complete carrier was deleted while a cut copy is still on disk.
//
// It is not safe for concurrent use. A turn is remembered as a 64-bit hash of its key, because a
// first ingest offers every turn the machine has. A collision only makes one offer merge instead of
// replacing, and the seed differs per pass, so the next rebuild settles it.
type LocalRun struct {
	store   *Store
	rebuild bool
	seed    maphash.Seed
	// offered holds, per turn, the fields some file of this pass has already stated.
	offered map[uint64]fieldSet
	// before holds the rows this pass changed as they stood when it began.
	before map[recordKey]storedRow
	// silent holds, per stored turn some file offered without a name the row has, those names.
	silent map[recordKey]fieldSet
	steps  stepRun
}

type recordKey struct{ tool, dedupe string }

func keyOf(r *usage.Record) recordKey { return recordKey{r.Tool, r.DedupeKey} }

// NewLocalRun starts a pass over local session files. rebuild says it is meant as one and will read
// every file the source has.
func (s *Store) NewLocalRun(rebuild bool) *LocalRun {
	return &LocalRun{
		store: s, rebuild: rebuild, seed: maphash.MakeSeed(),
		offered: make(map[uint64]fieldSet), before: make(map[recordKey]storedRow),
		silent: make(map[recordKey]fieldSet), steps: newStepRun(),
	}
}

// Insert writes one file's records, restates the ones already stored, and returns how many were new.
func (l *LocalRun) Insert(ctx context.Context, recs []usage.Record) (int, error) {
	// A row this pass inserted has no history to have restated.
	history := make([]usage.Record, 0, len(recs))
	for i := range recs {
		if !l.offered[l.hash(&recs[i])].has(fieldInserted) {
			history = append(history, recs[i])
		}
	}
	before, err := l.store.storedRows(ctx, history)
	if err != nil {
		return 0, err
	}
	for i := range history {
		r := &history[i]
		row, stored := before[keyOf(r)]
		if !stored {
			l.offered[l.hash(r)] |= fieldInserted
			continue
		}
		if unstated := row.unstatedBy(r); unstated != 0 {
			l.silent[keyOf(r)] |= unstated
		}
	}
	inserted, w, err := l.write(ctx, recs, len(before) > 0)
	if err != nil {
		return inserted, err
	}
	return inserted, l.remember(ctx, before, history, &w)
}

func (l *LocalRun) hash(r *usage.Record) uint64 { return maphash.Comparable(l.seed, keyOf(r)) }

func (l *LocalRun) write(ctx context.Context, recs []usage.Record, watched bool) (int, Restated, error) {
	if len(recs) == 0 {
		return 0, Restated{}, nil
	}
	replace := make(map[*usage.Record]fieldSet, len(recs))
	for i := range recs {
		replace[&recs[i]] = l.offer(&recs[i])
	}
	args := func(r *usage.Record, repoID int64) []any { return restateArgs(r, repoID, replace[r]) }
	return l.store.insertWith(ctx, recs, restateActivitySQL, args, watched)
}

// offer remembers what r states and returns the fields it may replace.
func (l *LocalRun) offer(r *usage.Record) fieldSet {
	key := l.hash(r)
	stated := statedFields(r)
	fresh := stated &^ l.offered[key]
	l.offered[key] |= stated
	if CarriedBySeveralFiles(r.Tool) && !l.rebuild {
		return 0
	}
	return fresh
}
