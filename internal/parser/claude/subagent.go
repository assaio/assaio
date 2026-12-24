package claude

import (
	"path/filepath"
	"strings"

	"github.com/assaio/assaio/internal/usage"
)

// agentDedupePrefix namespaces a completed sub-agent aggregate's DedupeKey, "agent:<id>".
const agentDedupePrefix = "agent:"

// SubagentID extracts <id> from a discovered subagents/agent-<id>.jsonl path.
func SubagentID(path string) string {
	base := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	return strings.TrimPrefix(base, "agent-")
}

// SuppressCovered drops any completed sub-agent aggregate ("agent:<id>") whose <id> is in covered,
// the sub-agents whose own turns are stored. The aggregate only summarizes the last of those turns,
// so keeping both would count it twice. An aggregate for any other id is kept: it is then the only
// record of that run.
func SuppressCovered(recs []usage.Record, covered map[string]struct{}) []usage.Record {
	if len(covered) == 0 {
		return recs
	}
	out := recs[:0]
	for i := range recs {
		if id, ok := strings.CutPrefix(recs[i].DedupeKey, agentDedupePrefix); ok {
			if _, dup := covered[id]; dup {
				continue
			}
		}
		out = append(out, recs[i])
	}
	return out
}
