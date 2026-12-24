package store

import (
	"context"
	"time"
)

// ModelTurns is per-model turn counts for the model-right-sizing metric: turns that
// produced output, and how many of those produced fewer than smallMax output tokens.
type ModelTurns struct {
	Model      string
	Turns      int64
	SmallTurns int64
	// ByTool splits the counts above by source and by how the turn was started, and holds the
	// part of each that made no tool call. The store reports it for every source: whether a zero
	// means "no call was made" or "this source writes no call down" is the reader's to settle
	// (parser.Answers).
	ByTool []ToolTurns
}

// ToolTurns is one source's share of a model's output-producing turns that ran the same way:
// inside a sub-agent (Sidechain) or not, and under one recorded start, "" when none was. NoCallTurns
// made no tool call, and SmallNoCallTurns of those produced fewer than smallMax output tokens.
type ToolTurns struct {
	Tool             string
	Entrypoint       string
	Sidechain        bool
	Turns            int64
	NoCallTurns      int64
	SmallNoCallTurns int64
}

// add folds one row into the model's totals.
func (m *ModelTurns) add(t ToolTurns, small int64) {
	m.Turns += t.Turns
	m.SmallTurns += small
	m.ByTool = append(m.ByTool, t)
}

// TurnSizing counts, per model, output-producing turns and how many produced fewer than
// smallMax output tokens. It reads the raw per-record grain that Usage's daily GROUP BY
// hides, so the model-right-sizing metric measures actual turns rather than day-aggregates.
func (s *Store) TurnSizing(ctx context.Context, since time.Time, smallMax int64) ([]ModelTurns, error) {
	return s.turnSizing(ctx, since, smallMax, LabelFilter{})
}

// TurnSizingFiltered is TurnSizing restricted to sessions carrying filter's annotations, so
// a narrowed analysis does not read one subset's models against the whole window's turns.
func (s *Store) TurnSizingFiltered(ctx context.Context, since time.Time, smallMax int64, filter LabelFilter) ([]ModelTurns, error) {
	return s.turnSizing(ctx, since, smallMax, filter)
}

const (
	turnSizingSelect = `
        SELECT model, tool, entrypoint, sidechain,
            COALESCE(SUM(CASE WHEN output_tokens > 0 THEN 1 ELSE 0 END), 0) AS turns,
            COALESCE(SUM(CASE WHEN output_tokens > 0 AND output_tokens < ? THEN 1 ELSE 0 END), 0) AS small,
            COALESCE(SUM(CASE WHEN output_tokens > 0 AND tool_calls = 0 THEN 1 ELSE 0 END), 0) AS no_call,
            COALESCE(SUM(CASE WHEN output_tokens > 0 AND output_tokens < ? AND tool_calls = 0
                              THEN 1 ELSE 0 END), 0) AS small_no_call
        FROM usage_record
        WHERE ts >= ? AND granularity = 'turn'`

	turnSizingGroup = `
        GROUP BY model, tool, entrypoint, sidechain
        ORDER BY model, tool, entrypoint, sidechain`

	turnSizingQuery = turnSizingSelect + turnSizingGroup

	turnSizingFilteredQuery = turnSizingSelect + labelSubquery + turnSizingGroup
)

func (s *Store) turnSizing(ctx context.Context, since time.Time, smallMax int64, filter LabelFilter) ([]ModelTurns, error) {
	query := turnSizingQuery
	args := []any{smallMax, smallMax, since.UTC().Format(time.RFC3339)}
	if !filter.Empty() {
		query = turnSizingFilteredQuery
		args = append(args, filter.args()...)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []ModelTurns
	for rows.Next() {
		var model string
		var small int64
		var t ToolTurns
		if err := rows.Scan(&model, &t.Tool, &t.Entrypoint, &t.Sidechain, &t.Turns, &small, &t.NoCallTurns, &t.SmallNoCallTurns); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].Model != model {
			out = append(out, ModelTurns{Model: model})
		}
		out[len(out)-1].add(t, small)
	}
	return out, rows.Err()
}
