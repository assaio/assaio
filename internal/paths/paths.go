// Package paths resolves assaio's data, config, and tool-log filesystem locations.
package paths

import (
	"os"
	"path/filepath"
	"runtime"
)

// Home returns the current user's home directory.
func Home() (string, error) { return os.UserHomeDir() }

// DataDir returns the assaio data directory, honoring XDG_DATA_HOME.
func DataDir() (string, error) {
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		return filepath.Join(x, "assaio"), nil
	}
	home, err := Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "assaio"), nil
}

// DBPath returns the path to the assaio SQLite database.
func DBPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "assaio.db"), nil
}

// ConfigPath returns the path to the assaio config file, honoring XDG_CONFIG_HOME.
func ConfigPath() (string, error) {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "assaio", "config.yaml"), nil
	}
	home, err := Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "assaio", "config.yaml"), nil
}

// ClaudeRoot returns the root directory of Claude Code session logs: the projects directory
// under CLAUDE_CONFIG_DIR, which Claude Code itself reads, else under home's .claude. A
// configured sources.claude still overrides both.
func ClaudeRoot(home string) string {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return filepath.Join(dir, "projects")
	}
	return filepath.Join(home, ".claude", "projects")
}

// ClaudeSettings returns the user's own Claude Code settings file, which sits beside the
// projects directory ClaudeRoot returns.
func ClaudeSettings(home string) string {
	return filepath.Join(filepath.Dir(ClaudeRoot(home)), "settings.json")
}

// CodexRoots returns the root directories of Codex session logs under home.
func CodexRoots(home string) []string {
	base := filepath.Join(home, ".codex")
	return []string{filepath.Join(base, "sessions"), filepath.Join(base, "archived_sessions")}
}

// GeminiRoot returns the root directory of Gemini CLI chat logs under home.
func GeminiRoot(home string) string {
	return filepath.Join(home, ".gemini")
}

// AgyRoot returns the root of Antigravity CLI's data. It sits under ~/.gemini and is not
// Gemini CLI: the two tools share a home directory and nothing else, which is why each has
// its own root here and its own narrow discovery glob rather than one shared scan.
func AgyRoot(home string) string {
	return filepath.Join(home, ".gemini", "antigravity-cli")
}

// CopilotRoot returns the root of GitHub Copilot CLI session state. The CLI resolves its
// own home as configDir -> COPILOT_HOME -> ~/.copilot, so COPILOT_HOME is honored here for
// the same reason: a user who relocated the CLI's data should not have to tell assaio about
// it a second time. A configured sources.copilot still overrides both.
func CopilotRoot(home string) string {
	if h := os.Getenv("COPILOT_HOME"); h != "" {
		return h
	}
	return filepath.Join(home, ".copilot")
}

// ClineRoots returns the root directories that may contain Cline task data under home:
// the Cline extension's global storage in each supported VS Code-family editor, and the
// Cline CLI data directory. Each root's tasks live under a "tasks" subdirectory.
func ClineRoots(home string) []string {
	return clineRootsFor(runtime.GOOS, home, os.Getenv("APPDATA"))
}

// clineEditorDirs are the VS Code-family user-data directory names that can host the Cline
// extension's globalStorage: stable VS Code, Insiders, VSCodium, and Cursor. The same
// publisher id lives under each, so Cline data is found wherever the user runs it.
var clineEditorDirs = []string{"Code", "Code - Insiders", "VSCodium", "Cursor"}

// clineRootsFor is the pure, OS-parameterized implementation behind ClineRoots: one
// globalStorage root per editor in clineEditorDirs order, then the Cline CLI data
// directory. Non-existent roots are skipped harmlessly at discovery time.
func clineRootsFor(goos, home, appdata string) []string {
	const extensionID = "saoudrizwan.claude-dev"
	var userData string
	switch goos {
	case "darwin":
		userData = filepath.Join(home, "Library", "Application Support")
	case "windows":
		if appdata == "" {
			appdata = filepath.Join(home, "AppData", "Roaming")
		}
		userData = appdata
	default:
		userData = filepath.Join(home, ".config")
	}
	roots := make([]string, 0, len(clineEditorDirs)+1)
	for _, editor := range clineEditorDirs {
		roots = append(roots, filepath.Join(userData, editor, "User", "globalStorage", extensionID))
	}
	return append(roots, filepath.Join(home, ".cline", "data"))
}
