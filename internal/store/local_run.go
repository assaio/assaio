package store

import (
	"context"
	"hash/maphash"

	"github.com/assaio/assaio/internal/usage"
)

// LocalRun inserts the records of every file one ingest pass over a source reads, and decides what
// each may change on a row that is already stored. The first offer of a name or a time in a pass
// replaces what is stored and every later one merges with it. The counters of a turn are taken whole
// from the reading that speaks for it (answers), which is how a corrected rule lowers a figure.
//
// Claude Code is the exception, because several transcripts can carry one of its turns: a forked,
// resumed or sub-agent transcript repeats a response of its origin and can stop before the result
// that counts its lines, and nothing in a record says which carrier it came from. So there the kind
// of pass decides, which the caller settles (startsRebuild in internal/ingest):
//
//   - a rebuild is meant to settle the source again and reads every file it has, so its first offer
//     replaces, counters included, and every later one merges;
//   - any other pass may miss a carrier, so every offer merges: no counter is lowered, and a corrected
//     name waits for a rebuild too.
//
// Every other source's key belongs to one file, so a re-read is that file's own answer in any pass;
// answers says how far a shorter copy of the log is kept from giving it. The counters have to be replaced together:
// a call classed differently moves between two purpose columns, and activity after the last closed
// turn of a growing file moves to the turn that closes next. Merging column by column would keep
// both places and count it twice.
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
	// newFile says the records now offered come from a path with no record of a read (StartFile).
	newFile bool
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

// StartFile says whether the store has a record, from any build, of reading the file whose records
// come next. One without may be a copy of a log it has. Without a call every file counts as read.
func (l *LocalRun) StartFile(readBefore bool) { l.newFile = !readBefore }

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
	answers, err := l.answers(ctx, recs)
	if err != nil {
		return 0, Restated{}, err
	}
	replace := make(map[*usage.Record]fieldSet, len(recs))
	for i := range recs {
		replace[&recs[i]] = l.offer(&recs[i], answers[i])
	}
	args := func(r *usage.Record, repoID int64) []any { return restateArgs(r, repoID, replace[r]) }
	return l.store.insertWith(ctx, recs, restateActivitySQL, args, watched)
}

// offer remembers what r states and returns the fields it may replace. answers is whether its counters
// speak for the turn, which only a source whose keys belong to one file is asked.
func (l *LocalRun) offer(r *usage.Record, answers bool) fieldSet {
	key := l.hash(r)
	stated := statedFields(r)
	fresh := stated &^ l.offered[key]
	l.offered[key] |= stated
	switch {
	case !CarriedBySeveralFiles(r.Tool) && answers:
		return fresh | fieldCounters
	case !CarriedBySeveralFiles(r.Tool):
		return fresh&^fieldCounters | fieldWithheld
	case l.rebuild:
		return fresh
	default:
		return 0
	}
}
