package store

import (
	"context"
	"strconv"
	"strings"

	"github.com/assaio/assaio/internal/usage"
)

// answers says which of one file's records speak for their turn's counters, for a source whose keys
// belong to one file. A copy of the log is a second file with the same keys, and it can stop earlier.
// A log can also attach activity to its last closed turn until the next one closes. So:
//
//   - a turn is settled where its file goes on after it, and the first such reading of a pass wins.
//     A whole-session aggregate counts as settled too, because its counts can move between its rows
//     as the session grows;
//   - the last turn of a file is still open. It loses once another reading holds the next turn, since
//     the activity after it may already be counted there. Otherwise a file the store has read before
//     answers for itself, even with less. A path with no such record may be a copy, or the same log
//     moved, and outside a rebuild it wins only where it counted at least as much. So does any later
//     reading within one pass.
//
// A reading wins or loses whole, because counters taken from two would no longer add up.
func (l *LocalRun) answers(ctx context.Context, recs []usage.Record) ([]bool, error) {
	out := make([]bool, len(recs))
	if len(recs) == 0 {
		return out, nil
	}
	last := &recs[len(recs)-1]
	settled := func(r *usage.Record) bool { return r != last || r.Granularity == "session" }
	stored, err := l.rivals(ctx, recs, settled)
	if err != nil {
		return nil, err
	}
	counted := make(map[recordKey]int64)
	for key := range stored {
		row := stored[key]
		counted[key] = row.activity()
	}
	for i := range recs {
		r := &recs[i]
		if CarriedBySeveralFiles(r.Tool) {
			continue
		}
		key, sum := keyOf(r), activityOf(r)
		most, rival := counted[key]
		switch {
		case settled(r) && !l.offered[l.hash(r)].has(fieldSettled):
			l.offered[l.hash(r)] |= fieldSettled
			out[i] = true
		case !settled(r) && l.overtaken(r, stored):
		default:
			out[i] = !rival || sum >= most
		}
		if out[i] {
			counted[key] = sum
		}
	}
	return out, nil
}

// rivals reads the stored rows an offer of recs has to be weighed against: those this pass has
// already written, the turn after an open one, and outside a rebuild the open one itself where a possible copy offers it.
func (l *LocalRun) rivals(ctx context.Context, recs []usage.Record, settled func(*usage.Record) bool) (map[recordKey]storedRow, error) {
	var wanted []usage.Record
	for i := range recs {
		r := &recs[i]
		if CarriedBySeveralFiles(r.Tool) {
			continue
		}
		open := !settled(r)
		if open && l.newFile && !l.rebuild || l.offered[l.hash(r)] != 0 {
			wanted = append(wanted, usage.Record{Tool: r.Tool, DedupeKey: r.DedupeKey})
		}
		if next := nextTurn(r); open && next != (recordKey{}) {
			wanted = append(wanted, usage.Record{Tool: next.tool, DedupeKey: next.dedupe})
		}
	}
	return l.store.storedRows(ctx, wanted)
}

// overtaken reports whether another reading of r's log holds the turn after it.
func (l *LocalRun) overtaken(r *usage.Record, stored map[recordKey]storedRow) bool {
	next := nextTurn(r)
	if _, found := stored[next]; found {
		return true
	}
	return l.offered[l.hash(&usage.Record{Tool: next.tool, DedupeKey: next.dedupe})] != 0
}

// nextTurn is the key of the turn after r where the source numbers its turns, "<log>:<position>",
// and the zero key where it does not.
func nextTurn(r *usage.Record) recordKey {
	i := strings.LastIndexByte(r.DedupeKey, ':')
	n, err := strconv.Atoi(r.DedupeKey[i+1:])
	if i < 0 || err != nil {
		return recordKey{}
	}
	return recordKey{r.Tool, r.DedupeKey[:i+1] + strconv.Itoa(n+1)}
}

func (s *storedRow) activity() int64 {
	var sum int64
	for _, n := range s.counters {
		sum += n
	}
	return sum
}

// activityOf totals the counters storedRow holds, for one offered record.
func activityOf(r *usage.Record) int64 {
	return r.LinesAdded + r.LinesRemoved + r.ReworkLines + r.Edits + r.ToolCalls + r.Rejected +
		r.Compactions + r.ToolReads + r.ToolSearches + r.ToolCommands + r.ToolWrites + r.ToolOther + r.ToolErrors
}
