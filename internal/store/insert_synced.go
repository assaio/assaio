package store

import (
	"context"

	"github.com/assaio/assaio/internal/usage"
)

// InsertSynced writes records a team member pushed from their own local store, restating a
// turn that is already stored as InsertLocal restates a re-read. The rows are the pusher's own
// re-read of their own append-only logs, and no other member can reach them: the sync
// endpoint prefixes every dedupe_key with "<member>:" and the member charset excludes the
// colon, so each row has exactly one possible writer (internal/server/handlers.go). Routing
// this through first-write-wins Insert instead made the team dashboard the one surface where
// a partial figure could never be corrected -- a Claude response synced mid-stream, whose
// output count only reaches its true total on the response's last line, stayed at the
// partial number for good.
//
// A push carries the member's own settled rows, so it is a rebuild in LocalRun's terms: its figure
// is the answer even when lower. A turn repeated inside one push only completes the row.
func (s *Store) InsertSynced(ctx context.Context, recs []usage.Record) (int, error) {
	// The restate watch is the local ingest's: a server operator cannot act on a member's
	// parser regression, and the member's own backfill already reports it to whoever can.
	inserted, _, err := s.NewLocalRun(true).write(ctx, recs, false)
	return inserted, err
}
