package store

import (
	"context"
	"errors"
	"slices"
)

// Size is the database file's page accounting: what it occupies, and how much of that is
// space SQLite freed but is holding on to. Deleting rows only ever moves bytes from the
// first number to the second -- nothing returns them to the filesystem but Vacuum.
type Size struct {
	Bytes, Reclaimable int64
}

// Size reports the store's on-disk footprint and its reclaimable share, so growth is
// legible before it becomes a surprise.
func (s *Store) Size(ctx context.Context) (Size, error) {
	var pageCount, pageSize, freelist int64
	for _, q := range []struct {
		sql string
		dst *int64
	}{
		{`PRAGMA page_count`, &pageCount},
		{`PRAGMA page_size`, &pageSize},
		{`PRAGMA freelist_count`, &freelist},
	} {
		if err := s.db.QueryRowContext(ctx, q.sql).Scan(q.dst); err != nil {
			return Size{}, err
		}
	}
	return Size{Bytes: pageCount * pageSize, Reclaimable: freelist * pageSize}, nil
}

var errCheckpointBusy = errors.New("another process had the store open. The rewrite failed. Retry 'assaio-agent compact' once the store is free")

// Vacuum rewrites the database without its free pages and truncates the write-ahead log,
// which is the only thing that shrinks the file and the only thing that takes deleted rows'
// bytes out of it. Rewriting needs roughly twice the size of what the store still holds in
// temporary disk space, so no command imposes it unasked on a store that holds history.
//
// The rewrite lands in the log and reaches the file at the checkpoint, which another connection's open
// transaction stops. SQLite reports that in the pragma's result row and not as an error.
func (s *Store) Vacuum(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `VACUUM`); err != nil {
		return err
	}
	var busy, logged, moved int
	err := s.db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logged, &moved)
	if err != nil {
		return err
	}
	if busy != 0 {
		return errCheckpointBusy
	}
	return nil
}

// PruneIngestState drops the tool's per-input rows whose path is not in keep, returning
// how many were removed. Vendors rotate their own logs, so without this the table would
// accumulate a row for every transcript ever seen and grow with install age rather than
// with what is actually on disk.
func (s *Store) PruneIngestState(ctx context.Context, tool string, keep map[string]bool) (int, error) {
	known, err := s.IngestPaths(ctx, tool)
	if err != nil {
		return 0, err
	}
	gone := slices.DeleteFunc(known, func(path string) bool { return keep[path] })
	return s.ForgetInputs(ctx, gone)
}

// IngestPaths returns every input any build has read for tool, unlike IngestState, which answers
// for one build.
func (s *Store) IngestPaths(ctx context.Context, tool string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path FROM ingest_file WHERE tool = ?`, tool)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var paths []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	return paths, rows.Err()
}

// ExpireInputs marks the per-input rows of paths as read by no build, so the next pass of any build
// reads those inputs again while the store still knows they exist.
func (s *Store) ExpireInputs(ctx context.Context, paths []string) error {
	return s.eachPath(ctx, `UPDATE ingest_file SET version = '' WHERE path = ?`, paths)
}

// ForgetInputs drops the per-input rows of paths in a single transaction, so the next pass reads
// those inputs again, and returns how many paths it was given.
func (s *Store) ForgetInputs(ctx context.Context, paths []string) (int, error) {
	if err := s.eachPath(ctx, `DELETE FROM ingest_file WHERE path = ?`, paths); err != nil {
		return 0, err
	}
	return len(paths), nil
}

// eachPath runs stmt once per path in a single transaction.
func (s *Store) eachPath(ctx context.Context, stmt string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	prepared, err := tx.PrepareContext(ctx, stmt)
	if err != nil {
		return err
	}
	defer func() { _ = prepared.Close() }()
	for _, p := range paths {
		if _, err := prepared.ExecContext(ctx, p); err != nil {
			return err
		}
	}
	return tx.Commit()
}
