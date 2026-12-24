package parser

import "github.com/assaio/assaio/internal/usage"

// toolClass is what a tool call was for.
type toolClass int

const (
	classOther toolClass = iota
	classRead
	classSearch
	classCommand
	classWrite
)

// toolClasses is an allowlist: an unlisted name -- an MCP tool, a newly shipped built-in,
// anything unknown -- falls into classOther by construction rather than being guessed at.
// It holds every tool vocabulary the parsers see; the names do not collide across tools.
var toolClasses = map[string]toolClass{
	"Read":         classRead,
	"NotebookRead": classRead,
	"WebFetch":     classRead,
	"Grep":         classSearch,
	"Glob":         classSearch,
	"WebSearch":    classSearch,
	"ToolSearch":   classSearch,
	"Bash":         classCommand,
	"BashOutput":   classCommand,
	"KillShell":    classCommand,
	"Edit":         classWrite,
	"Write":        classWrite,
	"MultiEdit":    classWrite,
	"NotebookEdit": classWrite,
	// Codex CLI names its tools in lower snake_case; the vocabulary varies by version.
	"read":               classRead,
	"read_file":          classRead,
	"view":               classRead,
	"open_page":          classRead,
	"fetch":              classRead,
	"grep":               classSearch,
	"glob":               classSearch,
	"search":             classSearch,
	"web_search":         classSearch,
	"shell":              classCommand,
	"exec":               classCommand,
	"bash":               classCommand,
	"run":                classCommand,
	"local_shell":        classCommand,
	"container.exec":     classCommand,
	"edit":               classWrite,
	"write":              classWrite,
	"apply_patch":        classWrite,
	"str_replace_editor": classWrite,
	// Antigravity CLI. finish is deliberately absent: it ends a conversation rather than doing
	// anything to a file or a shell, so it belongs in classOther, which an unlisted name reaches
	// by construction. So do its task and sub-agent tools.
	"run_command":   classCommand,
	"write_to_file": classWrite,
}

// antigravityClasses holds the names classed for Antigravity CLI alone. They are common enough
// that a server can expose a tool of the same name to another source, and there the name is
// unlisted like any other tool that source does not ship.
var antigravityClasses = map[string]toolClass{
	"search_web": classSearch,
	"write_file": classWrite,
	"edit_file":  classWrite,
}

// ToolCounts splits tool calls by purpose, mirroring usage.Record's ToolReads..ToolOther.
// Shared by the parsers whose logs name their tool calls; the name is classified here and
// then dropped -- neither it nor any tool input is ever stored (PRIVACY.md).
type ToolCounts struct {
	Reads, Searches, Commands, Writes, Other int64
}

// Add tallies one tool call under the purpose its name maps to.
func (c *ToolCounts) Add(name string) { c.tally(toolClasses[name]) }

// AddAntigravity is Add for a call Antigravity CLI made, which classes that CLI's own names too.
func (c *ToolCounts) AddAntigravity(name string) {
	if class, ok := antigravityClasses[name]; ok {
		c.tally(class)
		return
	}
	c.Add(name)
}

func (c *ToolCounts) tally(class toolClass) {
	switch class {
	case classRead:
		c.Reads++
	case classSearch:
		c.Searches++
	case classCommand:
		c.Commands++
	case classWrite:
		c.Writes++
	default:
		c.Other++
	}
}

// Total is every bucket summed; it must equal the record's ToolCalls.
func (c *ToolCounts) Total() int64 {
	return c.Reads + c.Searches + c.Commands + c.Writes + c.Other
}

// StepKind maps a tool name to the step vocabulary usage.Step records. It reads the same
// allowlist ToolCounts does, so a turn's counts and its steps can never become two opinions
// about one tool name.
func StepKind(name string) string {
	switch toolClasses[name] {
	case classRead:
		return usage.StepRead
	case classSearch:
		return usage.StepSearch
	case classCommand:
		return usage.StepCommand
	case classWrite:
		return usage.StepEdit
	default:
		return usage.StepOther
	}
}
