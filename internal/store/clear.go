package store

import (
	"context"
	"database/sql"
	"time"
)

// ClearScope selects what one clear removes. A zero Before and an empty Tool select everything.
type ClearScope struct {
	Before time.Time
	Tool   string
	// Labels also takes the annotations of the sessions this scope removes entirely.
	Labels bool
}

func (c ClearScope) everything() bool { return c.Before.IsZero() && c.Tool == "" }

// Cleared counts the rows one clear removed.
type Cleared struct {
	Records, Labels, Archived int64
}

// Clear deletes usage records older than before (if non-zero) and/or matching tool (if
// non-empty), returning the number of rows removed. It never touches a session label.
func (s *Store) Clear(ctx context.Context, before time.Time, tool string) (int64, error) {
	done, err := s.ClearScoped(ctx, ClearScope{Before: before, Tool: tool})
	return done.Records, err
}

// ClearScoped deletes everything scope selects in one transaction, so a clear that fails has
// removed nothing.
//
// A clear that is not time-scoped also drops the ingest watermarks of the inputs it just
// unread, so a plain `backfill` re-reads what is still on disk. Without that, every input still
// matches on size/mtime/version and the re-import silently imports nothing. A time-scoped
// clear deliberately keeps them: pruning history is a request to forget records, not to
// re-read them on the next run. A clear of everything also empties the legacy archive, the
// repository registry and the history of ingest runs, and draws a new salt: with no usage row
// left, a repository name, a keyed hash of a path or a count of what was read when has no figure
// to serve. A narrower clear leaves the archive whole.
func (s *Store) ClearScoped(ctx context.Context, scope ClearScope) (Cleared, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Cleared{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var done Cleared
	// A label's scope is read from the usage rows the next statement removes.
	if scope.Labels {
		if done.Labels, err = clearLabels(ctx, tx, scope); err != nil {
			return Cleared{}, err
		}
	}
	if done.Records, err = clearRecords(ctx, tx, scope.Before, scope.Tool); err != nil {
		return Cleared{}, err
	}
	if err := clearSteps(ctx, tx, scope.Before, scope.Tool); err != nil {
		return Cleared{}, err
	}
	if err := forgetCoveredAgents(ctx, tx, scope.Before, scope.Tool); err != nil {
		return Cleared{}, err
	}
	if scope.Before.IsZero() {
		if err := forgetIngested(ctx, tx, scope.Tool); err != nil {
			return Cleared{}, err
		}
	}
	if scope.everything() {
		if done.Archived, err = emptyLegacyArchive(ctx, tx); err != nil {
			return Cleared{}, err
		}
		if err := forgetRepositories(ctx, tx); err != nil {
			return Cleared{}, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM ingest_source`); err != nil {
			return Cleared{}, err
		}
	}
	// A digest compares this window against what the last run reported. Rows deleted here are
	// not a change in how the tools were used, but nothing downstream can tell the difference
	// -- so the comparison basis goes with the records it described, and the next digest says
	// it has none rather than reporting the deletion as movement.
	if _, err := tx.ExecContext(ctx, `DELETE FROM digest_snapshot`); err != nil {
		return Cleared{}, err
	}
	if err := tx.Commit(); err != nil {
		return Cleared{}, err
	}
	return done, nil
}

func clearRecords(ctx context.Context, tx *sql.Tx, before time.Time, tool string) (int64, error) {
	switch {
	case !before.IsZero() && tool != "":
		return rowsAffected(tx.ExecContext(ctx, `DELETE FROM usage_record WHERE ts < ? AND tool = ?`,
			before.UTC().Format(time.RFC3339), tool))
	case !before.IsZero():
		return rowsAffected(tx.ExecContext(ctx, `DELETE FROM usage_record WHERE ts < ?`,
			before.UTC().Format(time.RFC3339)))
	case tool != "":
		return rowsAffected(tx.ExecContext(ctx, `DELETE FROM usage_record WHERE tool = ?`, tool))
	default:
		return rowsAffected(tx.ExecContext(ctx, `DELETE FROM usage_record`))
	}
}

// scopedLabelDelete takes the labels of the sessions whose every usage row is in scope. No
// index covers session_id, so the sessions are grouped in one scan of usage_record rather than
// looked up per label. Each axis is bound twice: once to ask whether it constrains anything,
// once to compare.
const scopedLabelDelete = `
        DELETE FROM session_label
        WHERE (session_id, member) IN (
            SELECT session_id, member FROM usage_record
            GROUP BY session_id, member
            HAVING MIN((? = '' OR ts < ?) AND (? = '' OR tool = ?)) = 1
        )`

// clearLabels removes the annotations of the sessions scope removes entirely. A session with a
// row outside the scope still exists afterwards, and a label with no usage row cannot be tied
// to a scope, so only a clear of everything takes that one.
func clearLabels(ctx context.Context, tx *sql.Tx, scope ClearScope) (int64, error) {
	if scope.everything() {
		return rowsAffected(tx.ExecContext(ctx, `DELETE FROM session_label`))
	}
	cutoff := ""
	if !scope.Before.IsZero() {
		cutoff = scope.Before.UTC().Format(time.RFC3339)
	}
	return rowsAffected(tx.ExecContext(ctx, scopedLabelDelete, cutoff, cutoff, scope.Tool, scope.Tool))
}

// clearSteps erases the step timeline under the same scope as the records. Without it a
// `clear` left every step behind -- session, timestamp, ordinal, kind, outcome, model and
// tokens for the whole history -- and the next backfill's INSERT OR IGNORE found them already
// present and printed steps=0, confirming to the person who asked to forget their history that
// there was nothing there.
func clearSteps(ctx context.Context, tx *sql.Tx, before time.Time, tool string) error {
	var err error
	switch {
	case !before.IsZero() && tool != "":
		_, err = tx.ExecContext(ctx, `DELETE FROM session_step WHERE ts < ? AND tool = ?`,
			before.UTC().Format(time.RFC3339), tool)
	case !before.IsZero():
		_, err = tx.ExecContext(ctx, `DELETE FROM session_step WHERE ts < ?`,
			before.UTC().Format(time.RFC3339))
	case tool != "":
		_, err = tx.ExecContext(ctx, `DELETE FROM session_step WHERE tool = ?`, tool)
	default:
		_, err = tx.ExecContext(ctx, `DELETE FROM session_step`)
	}
	return err
}

// forgetIngested drops the per-input watermarks of tool (or of every tool when empty), so
// the next backfill re-reads those inputs instead of skipping them as unchanged.
func forgetIngested(ctx context.Context, tx *sql.Tx, tool string) error {
	var err error
	if tool == "" {
		_, err = tx.ExecContext(ctx, `DELETE FROM ingest_file`)
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM ingest_file WHERE tool = ?`, tool)
	}
	return err
}

// rowsAffected folds the two-step Exec-then-count into one call for the delete paths whose
// return value is a count.
func rowsAffected(res sql.Result, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
