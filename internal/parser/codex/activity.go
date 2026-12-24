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

// patchApplyEnd is the payload of a completed Codex file-edit application. Changes is
// kept as raw per-file entries so one malformed file's diff never drops the others in
// the same event.
type patchApplyEnd struct {
	CallID  string                     `json:"call_id"`
	Success bool                       `json:"success"`
	Changes map[string]json.RawMessage `json:"changes"`
}

// itemKind reads only the type of a finished thread item. Every item type shares the
// item_completed event, and only one of them is this parser's to read.
type itemKind struct {
	Item payloadKind `json:"item"`
}

// fileChangeDone is an item_completed payload whose item is a FileChange: the shape a file-edit
// application is persisted in by a build that writes no patch_apply_end. Codex converts either
// record into the other with the item's id as the event's call_id, the same changes, and
// success meaning a status of completed; this parser reads the two the same way.
type fileChangeDone struct {
	Item struct {
		ID      string                     `json:"id"`
		Status  string                     `json:"status"`
		Changes map[string]json.RawMessage `json:"changes"`
	} `json:"item"`
}

// The statuses a patch application ends in. Any other value, or none, is not an outcome this
// parser can read.
const (
	fileChangeItem = "FileChange"
	patchCompleted = "completed"
	patchFailed    = "failed"
	patchDeclined  = "declined"
)

// patchRecord is which of the two records reported a patch application.
type patchRecord uint8

const (
	patchEvent patchRecord = iota + 1
	patchItem
)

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

// applyPatchApplyEnd reads one patch application reported as its own event.
func (st *parseState) applyPatchApplyEnd(payload json.RawMessage) {
	var p patchApplyEnd
	if err := json.Unmarshal(payload, &p); err != nil {
		st.skipped++
		return
	}
	st.applyPatch(patchEvent, p.CallID, p.Changes, p.Success)
}

// applyItemCompleted reads a patch application reported as a FileChange item. An item of any
// other type is filtered. An item that names itself a FileChange and cannot be read, or ends
// in a status with no known outcome, is skipped: it is an edit this parser recognised and
// could not count.
func (st *parseState) applyItemCompleted(payload json.RawMessage) {
	var k itemKind
	if err := json.Unmarshal(payload, &k); err != nil || k.Item.Type != fileChangeItem {
		return
	}
	var p fileChangeDone
	if err := json.Unmarshal(payload, &p); err != nil {
		st.skipped++
		return
	}
	switch p.Item.Status {
	case patchCompleted:
		st.applyPatch(patchItem, p.Item.ID, p.Item.Changes, true)
	case patchFailed, patchDeclined:
		st.applyPatch(patchItem, p.Item.ID, p.Item.Changes, false)
	default:
		st.skipped++
	}
}

// applyPatch counts one patch application as a single edit, then counts added/removed diff
// lines and rework per file. An application that did not apply contributes no lines, only the
// attempt and a tool error. Codex's own conversion between the two records carries the call id
// across, so an id already counted from the other record is not counted again; an application
// with no id cannot be matched and is counted.
func (st *parseState) applyPatch(from patchRecord, id string, changes map[string]json.RawMessage, ok bool) {
	if id != "" {
		if first, seen := st.patched[id]; seen && first != from {
			return
		}
		st.patched[id] = from
	}
	// Counted on failure too: the write was attempted, and an error with no call to divide
	// by makes every rate over the two meaningless.
	st.pending.patchWrites++
	st.steps.edits(st, changedPaths(changes), ok)
	if !ok {
		st.pending.toolErrors++
		return
	}
	st.pending.edits++
	for file, raw := range changes {
		added, removed := changeLineCounts(raw)
		st.pending.linesAdded += added
		st.pending.linesRemoved += removed
		st.pending.reworkLines += parser.Rework(st.addedSoFar, file, added, removed)
	}
}
