package store

import (
	"context"
	"database/sql"
	"time"
)

// SessionRow is one session's aggregated activity across every usage_record row sharing
// its session_id: identity (SessionID/Project/Tool/Model), its first/last turn
// timestamps, turn/output/edit/compaction counts, the largest context window it reached
// (PeakContextTokens), and its resume-safe focused work time (ActiveMinutes). Model is
// the odd one out among the identity fields -- see its own doc comment below. The two
// derived signals below are computed in SQL, not from wall-clock duration, because a
// Claude session_id is long-lived and reused across --resume, so raw last-minus-first is
// the id's lifespan, not work time.
type SessionRow struct {
	SessionID string
	Project   string
	Tool      string
	// Model is representative, not constant: MAX(model) across the group, picked
	// arbitrarily by sort order. A Task sub-agent record shares its parent turn's
	// session_id but can carry a different model, so this is not a fact true of every
	// row in the group (see Sessions).
	Model string
	// Member is "" for purely local usage; non-empty only on a central store synced
	// from a team member (see internal/server). Part of the GROUP BY key alongside
	// session_id (see Sessions), so two different members' local installs coincidentally
	// reusing the same session_id -- never expected in practice, since each is a locally
	// generated UUID -- still get their own SessionRow rather than being blended into one.
	Member string
	// Entrypoint is how the session was started ("cli", "sdk-py", ...): the one name its rows
	// carry, a row carrying none following the session. It is "" both when no row names one and
	// when they name several, and MixedEntrypoints is what tells the two apart. Kept off the
	// metric-plugin wire (internal/plugin.sessionWire).
	Entrypoint       string
	MixedEntrypoints bool
	FirstTs          time.Time
	LastTs           time.Time
	Turns            int64
	// OutputTokens is summed output tokens: work produced, not cumulative cache reads.
	OutputTokens int64
	// PeakContextTokens is the largest single-turn context window (cache_read + input)
	// the session reached: the honest answer to "how large did the context get".
	PeakContextTokens int64
	Edits             int64
	Compactions       int64
	// ActiveMinutes is the sum of inter-turn gaps that are <= 30 minutes: focused work
	// time that excludes the long idle spans a resumed session_id spans.
	ActiveMinutes float64
	// Task, Outcome and Difficulty are what a person annotated this session with (see
	// internal/label); "" on every axis nobody set, which is most sessions. Deliberately
	// absent from the metric-plugin wire (internal/plugin.sessionWire): annotations are
	// local, and widening what leaves this machine is a decision, not a side effect.
	Task, Outcome, Difficulty string
	// RepoID is the one repository the session's rows resolved to (store.RepositoryAt), 0 when
	// none or more than one did. A local row id, meaningless outside this store; Project is the
	// name a reader sees for it.
	RepoID int64
}

// activeGapCeilingMinutes bounds an inter-turn gap counted as focused work: a longer gap
// is treated as the session having been left and resumed, not continuous engagement.
const activeGapCeilingMinutes = 30

// Sessions groups usage_record rows with timestamp >= since by (session_id, member) and
// returns one SessionRow per group, ordered by session_id then member. Grouping on the
// pair rather than session_id alone matters only for a central store: it keeps two
// different members' usage_record rows apart even in the never-expected case that their
// locally generated session_ids collide, instead of silently blending their activity into
// one row under whichever member sorts last. Project is the session's shown name
// (sessionLabelExpr, shownNames): empty when its rows name two projects. Tool/Model use MAX to
// keep the query strict-SQL and portable; Tool is genuinely constant within a (session_id,
// member) group, but Model is not, since a Task sub-agent record shares its parent
// session_id under a different model -- see SessionRow.Model. ActiveMinutes sums, via a
// window function over each group's ordered turns, only the inter-turn gaps <=
// activeGapCeilingMinutes; ts is sliced to its second-precision prefix so julianday
// parses it without depending on the driver's timezone-suffix support.
//
// Every per-turn figure -- Turns, PeakContextTokens and the gaps ActiveMinutes sums -- reads
// only the rows this build labelled 'turn'. A session-grain row summarizes many requests
// (a completed Claude sub-agent is one, migration 0006), and counting it as a turn is the
// exact misread the granularity rule exists to prevent. Whole-session figures -- the
// timestamps, output tokens, edits and compactions -- keep every row, because those are
// honest at either grain.
func (s *Store) Sessions(ctx context.Context, since time.Time) ([]SessionRow, error) {
	return s.sessions(ctx, since, LabelFilter{})
}

// SessionsFiltered is Sessions restricted to sessions carrying filter's annotations. An
// empty filter returns exactly what Sessions returns.
func (s *Store) SessionsFiltered(ctx context.Context, since time.Time, filter LabelFilter) ([]SessionRow, error) {
	return s.sessions(ctx, since, filter)
}

// The session queries are spelled out in full for the reason attribution.go states. sl is
// joined for the annotations; the aggregate is MAX only to keep the query strict-SQL, since
// a label is constant within a (session_id, member) group by its own primary key.
const (
	sessionsSelect = `
        WITH gaps AS (
            SELECT session_id, member,
                   (julianday(substr(ts, 1, 19))
                    - LAG(julianday(substr(ts, 1, 19)))
                        OVER (PARTITION BY session_id, member ORDER BY ts)) * 1440.0 AS gap_min
            FROM usage_record
            WHERE ts >= ? AND granularity = 'turn'
        ),
        active AS (
            SELECT session_id, member, SUM(gap_min) AS active_min
            FROM gaps
            WHERE gap_min IS NOT NULL AND gap_min <= ?
            GROUP BY session_id, member
        ),` + shownNames + `,
        grouped AS (
            SELECT r.session_id, r.member,
                   ` + sessionLabelExpr + ` AS label,
                   ` + sessionRepoExpr + ` AS repo_id,
                   MAX(r.entrypoint) AS entrypoint,
                   COUNT(DISTINCT NULLIF(r.entrypoint, '')) > 1 AS mixed_entrypoints,
                   MAX(r.tool) AS tool, MAX(r.model) AS model,
                   MIN(r.ts) AS first_ts, MAX(r.ts) AS last_ts,
                   SUM(CASE WHEN r.granularity = 'turn' THEN 1 ELSE 0 END) AS turns,
                   SUM(r.output_tokens) AS output_tokens,
                   COALESCE(MAX(CASE WHEN r.granularity = 'turn'
                                     THEN r.cache_read_tokens + r.input_tokens END), 0) AS peak,
                   SUM(r.edits) AS edits, SUM(r.compactions) AS compactions,
                   COALESCE(MAX(a.active_min), 0.0) AS active_min,
                   COALESCE(MAX(sl.task), '') AS task, COALESCE(MAX(sl.outcome), '') AS outcome,
                   COALESCE(MAX(sl.difficulty), '') AS difficulty
            FROM usage_record r
            LEFT JOIN active a ON a.session_id = r.session_id AND a.member = r.member
            LEFT JOIN session_label sl ON sl.session_id = r.session_id AND sl.member = r.member
            WHERE r.ts >= ?`

	sessionsGroup = `
            GROUP BY r.session_id, r.member
        )
        SELECT g.session_id, COALESCE(shown_name.name, g.label), g.tool, g.model, g.member,
               g.first_ts, g.last_ts, g.turns, g.output_tokens, g.peak, g.edits, g.compactions,
               g.active_min, g.task, g.outcome, g.difficulty, g.repo_id,
               CASE WHEN g.mixed_entrypoints THEN '' ELSE g.entrypoint END, g.mixed_entrypoints
        FROM grouped g
        LEFT JOIN shown_name ON shown_name.label = g.label AND shown_name.repo_id = g.repo_id
        ORDER BY g.session_id, g.member`

	sessionsQuery = sessionsSelect + sessionsGroup

	sessionsFilteredQuery = sessionsSelect + aliasedLabelSubquery + sessionsGroup
)

func (s *Store) sessions(ctx context.Context, since time.Time, filter LabelFilter) ([]SessionRow, error) {
	sinceStr := since.UTC().Format(time.RFC3339)
	query := sessionsQuery
	args := []any{sinceStr, activeGapCeilingMinutes, sinceStr}
	if !filter.Empty() {
		query = sessionsFilteredQuery
		args = append(args, filter.args()...)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []SessionRow
	for rows.Next() {
		row, err := scanSessionRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// scanSessionRow scans one Sessions row, parsing its RFC3339 first/last timestamps.
func scanSessionRow(rows *sql.Rows) (SessionRow, error) {
	var r SessionRow
	var firstTs, lastTs string
	if err := rows.Scan(&r.SessionID, &r.Project, &r.Tool, &r.Model, &r.Member,
		&firstTs, &lastTs, &r.Turns, &r.OutputTokens, &r.PeakContextTokens,
		&r.Edits, &r.Compactions, &r.ActiveMinutes,
		&r.Task, &r.Outcome, &r.Difficulty, &r.RepoID,
		&r.Entrypoint, &r.MixedEntrypoints); err != nil {
		return SessionRow{}, err
	}
	first, err := time.Parse(time.RFC3339, firstTs)
	if err != nil {
		return SessionRow{}, err
	}
	last, err := time.Parse(time.RFC3339, lastTs)
	if err != nil {
		return SessionRow{}, err
	}
	r.FirstTs, r.LastTs = first, last
	return r, nil
}
