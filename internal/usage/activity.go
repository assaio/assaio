package usage

// ClearActivity zeroes the counts assaio derives from a log's edits and tool calls, leaving the
// vendor's own token figures and every name.
func (r *Record) ClearActivity() {
	r.LinesAdded, r.LinesRemoved, r.ReworkLines = 0, 0, 0
	r.Edits, r.ToolCalls, r.Rejected, r.Compactions = 0, 0, 0, 0
	r.ToolReads, r.ToolSearches, r.ToolCommands, r.ToolWrites, r.ToolOther = 0, 0, 0, 0, 0
	r.ToolErrors = 0
}
