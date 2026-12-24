package ingest

import (
	"context"
	"time"

	"github.com/assaio/assaio/internal/parser/claude"
	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/usage"
)

// claudeTool is the Tool label the Claude Code parser stamps, named once because ingest uses
// it both as a Result label and as the scope of the superseded-aggregate cleanup.
const claudeTool = "claude-code"

// ingestSubagents parses and inserts every sub-agent transcript, adds to covered each one that
// yielded a turn, and then drops the stored aggregate of every covered sub-agent. A transcript
// that disappears later stays covered, because the store keeps both its turns and the fact.
func ingestSubagents(ctx context.Context, st *store.Store, sk *skipper, res *Result, inputs []input,
	cache *projectCache, covered map[string]struct{},
) error {
	read := make(map[string]time.Time)
	now := time.Now()
	for _, in := range inputs {
		id := claude.SubagentID(in.path)
		var last time.Time
		err := ingestInput(ctx, sk, cache, res, in, func() (parsed, error) {
			recs, steps, skipped, err := parseFile(in.path, claude.ParseAll)
			last = lastTurn(recs, now)
			return parsed{Records: claude.SuppressCovered(recs, covered), Steps: steps, Skipped: skipped}, err
		})
		if err != nil {
			return err
		}
		if id == "" || last.IsZero() {
			continue
		}
		covered[id] = struct{}{}
		if last.After(read[id]) {
			read[id] = last
		}
	}
	_, err := st.CoverAgents(ctx, claudeTool, read)
	return err
}

// lastTurn is the time of the newest turn in recs the store will keep, or zero when there is none.
// Only turns count: a sub-agent can launch another, so its transcript may hold nothing but that
// one's aggregate.
func lastTurn(recs []usage.Record, now time.Time) time.Time {
	var last time.Time
	for i := range recs {
		r := &recs[i]
		if r.Granularity == "turn" && r.Timestamp.After(last) && usage.CheckTimestamp(r.Timestamp, now) == nil {
			last = r.Timestamp
		}
	}
	return last
}
