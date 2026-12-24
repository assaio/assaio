package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// agentKeyPrefix is how internal/parser/claude keys a completed sub-agent's aggregate row,
// "agent:<id>".
const agentKeyPrefix = "agent:"

// CoveredAgents returns the ids of tool's sub-agents whose own turns this store already holds,
// whether or not the transcript they were read from still exists.
func (s *Store) CoveredAgents(ctx context.Context, tool string) (map[string]struct{}, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT dedupe_key FROM covered_subagent WHERE tool = ?`, tool)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	covered := make(map[string]struct{})
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		covered[strings.TrimPrefix(key, agentKeyPrefix)] = struct{}{}
	}
	return covered, rows.Err()
}

// CoverAgents remembers that the turns of tool's sub-agents are stored -- lastTurn maps each id to
// its newest one -- and deletes the aggregate row of every covered sub-agent, named here or before.
// Suppressing an aggregate at parse time only keeps a new one out; one stored before the
// sub-agent's transcript was readable stays beside the detailed turns and counts the same work
// twice. Remembering and deleting share a transaction, so an aggregate is never gone while nothing
// says why.
//
// Call it only after the turns themselves are stored: the aggregate may be the run's one record
// until then. Apart from Clear this is the only path that deletes a stored record; a record that is
// merely re-read is restated, never replaced -- see LocalRun.
//
// The match is on the locally written key and deliberately not widened to the
// "<member>:agent:<id>" form a central store holds: that row belongs to the member who pushed it,
// and only their own agent knows which of their sub-agents' turns exist.
func (s *Store) CoverAgents(ctx context.Context, tool string, lastTurn map[string]time.Time) (dropped int64, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	for id, at := range lastTurn {
		if _, err := tx.ExecContext(ctx, `
            INSERT INTO covered_subagent (tool, dedupe_key, last_turn) VALUES (?, ?, ?)
            ON CONFLICT (tool, dedupe_key) DO UPDATE SET last_turn = MAX(last_turn, excluded.last_turn)`,
			tool, agentKeyPrefix+id, at.UTC().Format(time.RFC3339)); err != nil {
			return 0, err
		}
	}
	dropped, err = rowsAffected(tx.ExecContext(ctx, `
        DELETE FROM usage_record
        WHERE tool = ? AND dedupe_key IN (SELECT dedupe_key FROM covered_subagent WHERE tool = ?)`,
		tool, tool))
	if err != nil {
		return 0, err
	}
	return dropped, tx.Commit()
}

// forgetCoveredAgents drops what is remembered about sub-agents under the scope of a clear: those
// whose every turn is older than before (if non-zero), of tool (if non-empty). It belongs in the
// transaction that deletes the turns. Left behind, the memory would vouch for turns the store no
// longer holds and keep a re-read parent's aggregate out for good.
func forgetCoveredAgents(ctx context.Context, tx *sql.Tx, before time.Time, tool string) error {
	cutoff := ""
	if !before.IsZero() {
		cutoff = before.UTC().Format(time.RFC3339)
	}
	_, err := tx.ExecContext(ctx, `
        DELETE FROM covered_subagent
        WHERE (?1 = '' OR last_turn < ?1) AND (?2 = '' OR tool = ?2)`, cutoff, tool)
	return err
}
