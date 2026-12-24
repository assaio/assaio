package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/assaio/assaio/internal/usage"
)

// ErrMemberRows refuses a snapshot of a pooled store: what a member's rows may be exported
// under is the team server's decision, and a local reader has no rule for it.
var ErrMemberRows = errors.New("the store holds team member rows")

// SnapshotRecord is one stored row with its repository claim. Project is the name a reader
// sees (shownNames). The branch, subpath, member and working directory are never read, so they
// are empty here whatever the store holds.
type SnapshotRecord struct {
	usage.Record
	// RepoID is the row's repository, 0 when it has none. Local to this store.
	RepoID int64
	// Ambiguous marks a row two reads assigned to different repositories or projects.
	Ambiguous bool
}

// SnapshotRows is one window as a single read transaction saw it: an ingest running beside the
// export cannot give the sessions a row the usage does not have, nor name a run whose records are
// not here.
type SnapshotRows struct {
	Usage    []SnapshotRecord
	Sessions []SessionRow
	// Steps is ordered by session, timeline and position; nil unless asked for.
	Steps []usage.Step
	// LastRuns is each source's most recent ingest run, by tool.
	LastRuns map[string]SourceRun
	// OldestStep is the earliest step the store holds in any window, zero when it holds none.
	OldestStep time.Time
}

const (
	memberRowsQuery = `
        SELECT EXISTS (SELECT 1 FROM usage_record WHERE member <> '')
            OR EXISTS (SELECT 1 FROM session_label WHERE member <> '')
            OR EXISTS (SELECT 1 FROM session_step WHERE member <> '')`

	snapshotUsageQuery = `
        WITH` + shownNames + `
        SELECT tool, dedupe_key, ts, model, granularity, entrypoint, session_id, sidechain,
               COALESCE(shown_name.name, project), usage_record.repo_id, project_conflict,
               input_tokens, output_tokens, cache_read_tokens, cache_write_tokens,
               cache_write_1h, reasoning_tokens,
               lines_added, lines_removed, edits, tool_calls,
               tool_reads, tool_searches, tool_commands, tool_writes, tool_other,
               tool_errors, rejected, compactions, rework_lines,
               skill, agent, cache_miss_reason
        FROM usage_record` + shownNameJoin + `
        WHERE ts >= ?
        ORDER BY ts, tool, dedupe_key`

	snapshotStepsQuery = `
        SELECT tool, session_id, timeline, ordinal, ts, kind, outcome, target_ref
        FROM session_step
        WHERE ts >= ?
        ORDER BY session_id, timeline, ordinal, tool, dedupe_key`

	snapshotLastRunsQuery = `
        SELECT tool, ran_at, discovered, parsed, records, skipped, zero_token
        FROM ingest_source
        WHERE id IN (SELECT MAX(id) FROM ingest_source GROUP BY tool)`
)

// Snapshot reads every record, session and, when steps is set, step with a timestamp >= since,
// in one transaction. It returns ErrMemberRows for a store a team has synced into, whether or
// not a member's row falls in the window.
func (s *Store) Snapshot(ctx context.Context, since time.Time, steps bool) (SnapshotRows, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SnapshotRows{}, err
	}
	defer func() { _ = tx.Rollback() }()
	return readSnapshot(ctx, tx, since, steps)
}

// readSnapshot takes every read through tx. The store has one connection, so a Store method called
// from here would wait for the transaction it is inside.
func readSnapshot(ctx context.Context, tx *sql.Tx, since time.Time, steps bool) (SnapshotRows, error) {
	var out SnapshotRows
	var pooled bool
	if err := tx.QueryRowContext(ctx, memberRowsQuery).Scan(&pooled); err != nil {
		return out, err
	}
	if pooled {
		return out, ErrMemberRows
	}
	floor := since.UTC().Format(time.RFC3339)
	var err error
	if out.Usage, err = collect(ctx, tx, scanSnapshotRecord, snapshotUsageQuery, floor); err != nil {
		return SnapshotRows{}, err
	}
	out.Sessions, err = collect(ctx, tx, scanSessionRow, sessionsQuery, floor, activeGapCeilingMinutes, floor)
	if err != nil {
		return SnapshotRows{}, err
	}
	if steps {
		if out.Steps, err = collect(ctx, tx, scanSnapshotStep, snapshotStepsQuery, floor); err != nil {
			return SnapshotRows{}, err
		}
	}
	runs, err := collect(ctx, tx, scanSourceRun, snapshotLastRunsQuery)
	if err != nil {
		return SnapshotRows{}, err
	}
	out.LastRuns = make(map[string]SourceRun, len(runs))
	for i := range runs {
		out.LastRuns[runs[i].Tool] = runs[i]
	}
	var oldest *string
	if err := tx.QueryRowContext(ctx, `SELECT MIN(ts) FROM session_step`).Scan(&oldest); err != nil {
		return SnapshotRows{}, err
	}
	out.OldestStep = parseStoredTime(oldest)
	return out, nil
}

// collect runs query inside tx and scans every row.
func collect[T any](ctx context.Context, tx *sql.Tx, scan func(*sql.Rows) (T, error), query string, args ...any) ([]T, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []T
	for rows.Next() {
		row, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func scanSnapshotRecord(rows *sql.Rows) (SnapshotRecord, error) {
	var r SnapshotRecord
	var ts string
	var conflict bool
	if err := rows.Scan(&r.Tool, &r.DedupeKey, &ts, &r.Model, &r.Granularity, &r.Entrypoint,
		&r.SessionID, &r.Sidechain, &r.Project, &r.RepoID, &conflict,
		&r.InputTokens, &r.OutputTokens, &r.CacheReadTokens, &r.CacheWriteTokens,
		&r.CacheWrite1hTokens, &r.ReasoningTokens,
		&r.LinesAdded, &r.LinesRemoved, &r.Edits, &r.ToolCalls,
		&r.ToolReads, &r.ToolSearches, &r.ToolCommands, &r.ToolWrites, &r.ToolOther,
		&r.ToolErrors, &r.Rejected, &r.Compactions, &r.ReworkLines,
		&r.Skill, &r.Agent, &r.CacheMissReason); err != nil {
		return SnapshotRecord{}, err
	}
	r.Ambiguous = conflict || r.RepoID < 0
	if r.Ambiguous {
		r.RepoID = 0
	}
	var err error
	r.Timestamp, err = time.Parse(time.RFC3339, ts)
	return r, err
}

func scanSnapshotStep(rows *sql.Rows) (usage.Step, error) {
	var s usage.Step
	var ts string
	if err := rows.Scan(&s.Tool, &s.SessionID, &s.Timeline, &s.Ordinal, &ts,
		&s.Kind, &s.Outcome, &s.TargetRef); err != nil {
		return usage.Step{}, err
	}
	var err error
	s.Timestamp, err = time.Parse(time.RFC3339, ts)
	return s, err
}

func scanSourceRun(rows *sql.Rows) (SourceRun, error) {
	var r SourceRun
	var ranAt string
	err := rows.Scan(&r.Tool, &ranAt, &r.Discovered, &r.Parsed, &r.Records, &r.Skipped, &r.ZeroToken)
	r.RanAt = parseStoredTime(&ranAt)
	return r, err
}
