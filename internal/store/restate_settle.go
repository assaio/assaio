package store

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/maphash"
	"time"

	"github.com/assaio/assaio/internal/usage"
)

// storedRow is a row's restatable columns at one moment, comparable with ==.
type storedRow struct {
	identityRow
	counters [13]int64
}

// remember keeps the rows of before that the write just reported by w has changed. w is only the
// signal that something did: it judges an offer against the row, while a merge may have kept it.
func (l *LocalRun) remember(ctx context.Context, before map[recordKey]storedRow, recs []usage.Record, w *Restated) error {
	if len(before) == 0 || w.Lowered+w.Identity.Rows == 0 {
		return nil
	}
	after, err := l.store.storedRows(ctx, recs)
	if err != nil {
		return err
	}
	for key := range before {
		was := before[key]
		if _, known := l.before[key]; !known && after[key] != was {
			l.before[key] = was
		}
	}
	return nil
}

// Restated reports what the pass changed on rows stored before it began, by comparing each with
// where the pass left it: a row one carrier lowered and the next restored has not moved. Call it
// once every file has been offered.
func (l *LocalRun) Restated(ctx context.Context) (Restated, error) {
	var w Restated
	for key, unstated := range l.silent {
		if unstated&^l.offered[maphash.Comparable(l.seed, key)] != 0 {
			w.Identity.Kept++
		}
	}
	keys := make([]usage.Record, 0, len(l.before))
	for key := range l.before {
		keys = append(keys, usage.Record{Tool: key.tool, DedupeKey: key.dedupe})
	}
	after, err := l.store.storedRows(ctx, keys)
	if err != nil {
		return w, err
	}
	for key := range l.before {
		was := l.before[key]
		now, ok := after[key]
		if !ok {
			continue
		}
		if now.lowerThan(&was) {
			w.Lowered++
		}
		c, err := now.changesFrom(&was, key)
		if err != nil {
			return w, err
		}
		w.Identity.Add(c)
	}
	return w, nil
}

// unstatedBy is the names the row has and r gives no answer for. A guessed project is not a missing
// answer, and an aggregate's context columns belong to whichever parent transcript carried it.
func (s *storedRow) unstatedBy(r *usage.Record) fieldSet {
	names := statedFields(&usage.Record{
		Model: s.model, Project: s.project, Entrypoint: s.entrypoint, GitBranch: s.branch,
		Skill: s.skill, Agent: s.agent, CacheMissReason: s.missReason,
	}) &^ (fieldCounters | fieldTS)
	if r.ProjectGuessed {
		names &^= fieldProject
	}
	if isAgentAggregate(r.Tool, r.DedupeKey) {
		names &^= fieldProject | fieldEntrypoint | fieldBranch
	}
	return names &^ statedFields(r)
}

func (s *storedRow) lowerThan(was *storedRow) bool {
	for i := range s.counters {
		if s.counters[i] < was.counters[i] {
			return true
		}
	}
	return false
}

func (s *storedRow) changesFrom(was *storedRow, key recordKey) (IdentityChanges, error) {
	at, err := time.Parse(time.RFC3339, s.ts)
	if err != nil {
		return IdentityChanges{}, fmt.Errorf("stored time of %s %s: %w", key.tool, key.dedupe, err)
	}
	return identityChanges(&was.identityRow, &usage.Record{
		Tool: key.tool, DedupeKey: key.dedupe, Timestamp: at, Model: s.model,
		Project: s.project, Subpath: s.subpath, Entrypoint: s.entrypoint, GitBranch: s.branch,
		Skill: s.skill, Agent: s.agent, CacheMissReason: s.missReason,
	}, s.repoID), nil
}

// storedRows returns the rows already stored for recs, by key.
func (s *Store) storedRows(ctx context.Context, recs []usage.Record) (map[recordKey]storedRow, error) {
	found := make(map[recordKey]storedRow)
	if len(recs) == 0 {
		return found, nil
	}
	pairs := make([][2]string, len(recs))
	for i := range recs {
		pairs[i] = [2]string{recs[i].Tool, recs[i].DedupeKey}
	}
	wanted, err := json.Marshal(pairs)
	if err != nil {
		return nil, err
	}
	// CROSS JOIN fixes the order: one point lookup per wanted key, never a scan of the table.
	rows, err := s.db.QueryContext(ctx, `
        SELECT u.tool, u.dedupe_key,
               u.ts, u.model, u.project, u.subpath, u.entrypoint, u.git_branch,
               u.skill, u.agent, u.cache_miss_reason, u.repo_id,
               u.lines_added, u.lines_removed, u.rework_lines, u.edits, u.tool_calls, u.rejected,
               u.compactions, u.tool_reads, u.tool_searches, u.tool_commands, u.tool_writes,
               u.tool_other, u.tool_errors
        FROM json_each(?) AS o CROSS JOIN usage_record AS u
          ON u.tool = json_extract(o.value, '$[0]') AND u.dedupe_key = json_extract(o.value, '$[1]')`,
		string(wanted))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var key recordKey
		var r storedRow
		dest := []any{
			&key.tool, &key.dedupe,
			&r.ts, &r.model, &r.project, &r.subpath, &r.entrypoint, &r.branch,
			&r.skill, &r.agent, &r.missReason, &r.repoID,
		}
		for i := range r.counters {
			dest = append(dest, &r.counters[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		found[key] = r
	}
	return found, rows.Err()
}
