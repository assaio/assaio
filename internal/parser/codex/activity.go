package codex

import (
	"encoding/json"

	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/usage"
)

// activity accumulates edit/tool-call/compaction signals seen between two token_count
// events, so they can be flushed onto the turn record the next token_count closes.
type activity struct {
	linesAdded, linesRemoved int64
	edits, compactions       int64
	reworkLines, toolErrors  int64
	byPurpose                parser.ToolCounts
	// patchWrites counts file edits Codex reports as their own record (a patch_apply_end
	// event or a FileChange item) instead of as a named tool call. Without them a Codex
	// window's write bucket is always empty and the explore-versus-produce split reads 0%
	// produced whatever the agent did.
	patchWrites int64
}

// flushInto folds a into r and resets a to zero, so nothing is ever counted twice. The
// tool-call total is the purpose split summed, so the two can never disagree.
func (a *activity) flushInto(r *usage.Record) {
	r.LinesAdded += a.linesAdded
	r.LinesRemoved += a.linesRemoved
	r.Edits += a.edits
	r.Compactions += a.compactions
	r.ReworkLines += a.reworkLines
	r.ToolErrors += a.toolErrors
	// A version that names its patch calls already counted them, so the event-derived
	// count is dropped rather than added twice.
	patches := a.patchWrites
	if a.byPurpose.Writes > 0 {
		patches = 0
	}
	r.ToolCalls += a.byPurpose.Total() + patches
	r.ToolReads += a.byPurpose.Reads
	r.ToolSearches += a.byPurpose.Searches
	r.ToolCommands += a.byPurpose.Commands
	r.ToolWrites += a.byPurpose.Writes + patches
	r.ToolOther += a.byPurpose.Other
	*a = activity{}
}

// payloadKind peeks at a payload's discriminator before deciding how to decode the rest
// of it, mirroring the tolerant unmarshal-then-filter pattern tokenCount already uses.
type payloadKind struct {
	Type string `json:"type"`
}

// applyEventMsg routes an event_msg payload by its own type: token_count carries usage
// deltas, patch_apply_end and a FileChange item carry edit activity. Other event_msg
// kinds (agent_message, task_started, ...) are filtered, not skipped.
func (st *parseState) applyEventMsg(payload json.RawMessage) {
	var k payloadKind
	if err := json.Unmarshal(payload, &k); err != nil {
		st.skipped++
		return
	}
	switch k.Type {
	case "token_count":
		st.applyTokenCount(payload)
	case "patch_apply_end":
		st.applyPatchApplyEnd(payload)
	case "item_completed":
		st.applyItemCompleted(payload)
	}
}
