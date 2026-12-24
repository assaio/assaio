package store

import (
	"context"
	"database/sql"
	"errors"
)

// legacyArchiveTable holds the Claude Code rows migration 0008 moved out of usage_record:
// usage the pre-0.12 parser stored once per content block instead of once per API response.
// Nothing queries it -- it exists so an upgrade never destroys history the user's own
// transcripts may no longer be able to rebuild, since Claude Code rotates its logs.
const legacyArchiveTable = "usage_record_pre_response_grain"

// rowQueryer is what a lookup needs from either the store's handle or a transaction.
type rowQueryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func hasLegacyArchive(ctx context.Context, q rowQueryer) (bool, error) {
	var name string
	err := q.QueryRowContext(ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`,
		legacyArchiveTable).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// LegacyArchiveRows reports how many pre-0.12 rows the archive still holds. Zero covers both
// states a caller treats identically: a store with no such history, and an archive already
// dropped. Callers use this to tell the user what is being kept and what removes it, so the
// space it holds is a decision rather than a surprise.
func (s *Store) LegacyArchiveRows(ctx context.Context) (int64, error) {
	exists, err := hasLegacyArchive(ctx, s.db)
	if err != nil || !exists {
		return 0, err
	}
	var rows int64
	// The identifier is this package's own constant, never caller input.
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+legacyArchiveTable).Scan(&rows); err != nil {
		return 0, err
	}
	return rows, nil
}

// emptyLegacyArchive deletes the archived rows and keeps the table, which is the shape a store
// that never had any is left in.
func emptyLegacyArchive(ctx context.Context, tx *sql.Tx) (int64, error) {
	exists, err := hasLegacyArchive(ctx, tx)
	if err != nil || !exists {
		return 0, err
	}
	return rowsAffected(tx.ExecContext(ctx, `DELETE FROM `+legacyArchiveTable))
}

// ensureLegacyArchive recreates a dropped archive empty, so statements that name the table run
// against every store alike.
func ensureLegacyArchive(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS `+legacyArchiveTable+` AS
        SELECT * FROM usage_record WHERE 0`)
	return err
}
