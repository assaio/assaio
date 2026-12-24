package paths

import (
	"os"
	"path/filepath"
	"slices"
)

// UnreadClaudeRoots returns the projects directories of Claude Code config directories under
// home (.claude and .claude-*) that roots does not cover. A machine holds one config directory
// per CLAUDE_CONFIG_DIR profile, and totals over some of them are silently partial. Candidates
// are only stat'ed, never opened, and compared by file identity, so a directory linked into a
// covered one, or into another candidate, is not reported.
func UnreadClaudeRoots(home string, roots []string) []string {
	var seen []os.FileInfo
	for _, root := range roots {
		if info, err := os.Stat(root); err == nil {
			seen = append(seen, info)
		}
	}
	// Glob's only error is a malformed pattern, which leaves nothing to report.
	profiles, _ := filepath.Glob(filepath.Join(home, ".claude-*", "projects"))
	var unread []string
	for _, dir := range append([]string{filepath.Join(home, ".claude", "projects")}, profiles...) {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		if slices.ContainsFunc(seen, func(s os.FileInfo) bool { return os.SameFile(s, info) }) {
			continue
		}
		seen = append(seen, info)
		unread = append(unread, dir)
	}
	return unread
}
