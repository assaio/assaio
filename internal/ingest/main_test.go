package ingest

import (
	"os"
	"testing"
)

// TestMain drops the variables that move a tool's log root away from the home directory a test
// sets: a run inside a Claude Code session inherits CLAUDE_CONFIG_DIR, and every test that
// ingests would then read the developer's own logs.
func TestMain(m *testing.M) {
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "COPILOT_HOME"} {
		if err := os.Unsetenv(name); err != nil {
			panic(err)
		}
	}
	os.Exit(m.Run())
}
