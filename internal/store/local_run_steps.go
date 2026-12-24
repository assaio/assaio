package store

import (
	"context"
	"encoding/json"
	"hash/maphash"

	"github.com/assaio/assaio/internal/usage"
)

// stepRun is what a pass remembers of the steps it wrote. A step takes the values of the last file
// that carries it, so only where the pass leaves one says whether a re-read changed it.
type stepRun struct {
	seed maphash.Seed
	// inserted holds a hash of every step this pass created, for the reason LocalRun.offered does.
	inserted map[uint64]struct{}
	before   map[stepKey]stepRow
}

// stepKey is session_step's UNIQUE key.
type stepKey struct{ tool, timeline, dedupe string }

// stepRow is the columns whose change a re-read reports.
type stepRow struct {
	ts, kind, model    string
	ordinal, targetRef int64
}

func newStepRun() stepRun {
	return stepRun{
		seed: maphash.MakeSeed(), inserted: make(map[uint64]struct{}), before: make(map[stepKey]stepRow),
	}
}

func (s *stepRun) hash(k stepKey) uint64 { return maphash.Comparable(s.seed, k) }

// InsertSteps writes one file's step sequence. Changed in the result is what the file changed, not
// what the pass did; StepsChanged says that.
func (l *LocalRun) InsertSteps(ctx context.Context, steps []usage.Step) (StepWrite, error) {
	keys := make([]stepKey, 0, len(steps))
	for i := range steps {
		k := stepKey{steps[i].Tool, steps[i].Timeline, steps[i].DedupeKey}
		if _, own := l.steps.inserted[l.steps.hash(k)]; !own {
			keys = append(keys, k)
		}
	}
	before, err := l.store.storedSteps(ctx, keys)
	if err != nil {
		return StepWrite{}, err
	}
	for _, k := range keys {
		if _, stored := before[k]; !stored {
			l.steps.inserted[l.steps.hash(k)] = struct{}{}
		}
	}
	w, err := l.store.InsertSteps(ctx, steps)
	if err != nil || w.Changed == 0 {
		return w, err
	}
	after, err := l.store.storedSteps(ctx, keys)
	if err != nil {
		return w, err
	}
	for k, was := range before {
		if _, known := l.steps.before[k]; !known && after[k] != was {
			l.steps.before[k] = was
		}
	}
	return w, nil
}

// StepsChanged is how many steps stored before the pass it left with a different time, kind,
// position, target or model. Call it once every file has been offered.
func (l *LocalRun) StepsChanged(ctx context.Context) (int, error) {
	keys := make([]stepKey, 0, len(l.steps.before))
	for k := range l.steps.before {
		keys = append(keys, k)
	}
	after, err := l.store.storedSteps(ctx, keys)
	if err != nil {
		return 0, err
	}
	changed := 0
	for k, was := range l.steps.before {
		now, stored := after[k]
		if was.model == "" {
			// A name where there was none is an answer arriving, not one replaced.
			was.model = now.model
		}
		if stored && now != was {
			changed++
		}
	}
	return changed, nil
}

// storedSteps returns the steps already stored under keys.
func (s *Store) storedSteps(ctx context.Context, keys []stepKey) (map[stepKey]stepRow, error) {
	found := make(map[stepKey]stepRow)
	if len(keys) == 0 {
		return found, nil
	}
	triples := make([][3]string, len(keys))
	for i, k := range keys {
		triples[i] = [3]string{k.tool, k.timeline, k.dedupe}
	}
	wanted, err := json.Marshal(triples)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
        SELECT s.tool, s.timeline, s.dedupe_key, s.ts, s.kind, s.model, s.ordinal, s.target_ref
        FROM json_each(?) AS o CROSS JOIN session_step AS s
          ON s.tool = json_extract(o.value, '$[0]') AND s.timeline = json_extract(o.value, '$[1]')
         AND s.dedupe_key = json_extract(o.value, '$[2]')`, string(wanted))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var k stepKey
		var v stepRow
		if err := rows.Scan(&k.tool, &k.timeline, &k.dedupe, &v.ts, &v.kind, &v.model, &v.ordinal, &v.targetRef); err != nil {
			return nil, err
		}
		found[k] = v
	}
	return found, rows.Err()
}
