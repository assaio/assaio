package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/usage"
)

func TestClearAllRequiresConfirmation(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataDir)
	dbDir := filepath.Join(dataDir, "assaio")
	if err := os.MkdirAll(dbDir, 0o750); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dbDir, "assaio.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Insert(context.Background(), []usage.Record{{
		Tool: "codex", DedupeKey: "1",
		Timestamp: time.Now(), Model: "m",
	}}); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"clear", "--all", "--yes"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "deleted 1") {
		t.Fatalf("clear output = %q", out.String())
	}
}

func TestClearRequiresScopeFlag(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"clear"})
	err := root.Execute()
	if err == nil {
		t.Fatal("expected error when no scope flag given")
	}
	if !strings.Contains(err.Error(), "--all, --older-than, --tool, or --labels") {
		t.Fatalf("error = %q", err)
	}
}

func TestClearRequiresYes(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"clear", "--all"})
	err := root.Execute()
	if err == nil {
		t.Fatal("expected error when --yes not given")
	}
	if !strings.Contains(err.Error(), "refusing to delete without --yes") {
		t.Fatalf("error = %q", err)
	}
}

// TestClearRejectsUnknownTool guards against a typo silently deleting nothing while
// reporting success: "claude" is not the stored tool name "claude-code".
func TestClearRejectsUnknownTool(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"clear", "--tool", "claude", "--yes"})
	err := root.Execute()
	if err == nil {
		t.Fatal("expected error for an unknown --tool value")
	}
	if !strings.Contains(err.Error(), "unknown tool") {
		t.Fatalf("error = %q, want an unknown-tool error", err)
	}
}

// Data a source wrote must be deletable per source, or `clear` stops being a privacy
// control for it. The accepted set comes from the depth matrix, not a list in the command.
func TestClearAcceptsEveryInTreeTool(t *testing.T) {
	for _, tool := range parser.Tools() {
		t.Run(tool, func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			root := NewRootCmd()
			var out bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetArgs([]string{"clear", "--tool", tool, "--yes"})
			if err := root.Execute(); err != nil {
				t.Fatalf("clear --tool %s: %v", tool, err)
			}
		})
	}
}

// TestClearRejectsAllCombinedWithScope guards the contradictory invocation where --all
// (delete everything) is silently narrowed by --older-than/--tool, leaving data the user
// believed was purged.
func TestClearRejectsAllCombinedWithScope(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"clear", "--all", "--tool", "codex", "--yes"})
	err := root.Execute()
	if err == nil {
		t.Fatal("expected error when --all is combined with --tool")
	}
	if !strings.Contains(err.Error(), "cannot be combined") {
		t.Fatalf("error = %q, want a contradiction error", err)
	}
}

// TestClearHelpSaysWhichLabelsItTakes: a label is the one row no re-import rebuilds, so the help
// must not promise a narrower deletion than --labels alone, or with --all, performs.
func TestClearHelpSaysWhichLabelsItTakes(t *testing.T) {
	help := strings.Join(strings.Fields(newClearCmd().Long), " ")
	for _, want := range []string{"Alone or with --all, it deletes every label", "with --older-than or --tool, only the labels of sessions"} {
		if !strings.Contains(help, want) {
			t.Errorf("clear help lacks %q:\n%s", want, help)
		}
	}
}

// An erasure that leaves the deleted rows readable in the file's free pages has not erased them.
func TestClearAllLeavesNoDeletedBytesInTheStoreFile(t *testing.T) {
	const marker = "zebra-marker-repository"
	dataDir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataDir)
	dbDir := filepath.Join(dataDir, "assaio")
	if err := os.MkdirAll(dbDir, 0o750); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dbDir, "assaio.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	recs := make([]usage.Record, 200)
	for i := range recs {
		recs[i] = usage.Record{
			Tool: "codex", DedupeKey: "k" + strings.Repeat("x", i), Granularity: "turn",
			Timestamp: time.Now(), Model: "m", Project: marker,
		}
	}
	if _, err := st.Insert(context.Background(), recs); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if !storeFilesContain(t, dbDir, marker) {
		t.Fatal("the fixture never reached the store file, so the test proves nothing")
	}

	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"clear", "--all", "--yes"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if storeFilesContain(t, dbDir, marker) {
		t.Error("the store's files still hold a deleted record's project name after clear --all")
	}
}

// storeFilesContain reports whether any file beside the store -- the database, its write-ahead
// log, its shared-memory index -- holds needle.
func storeFilesContain(t *testing.T, dir, needle string) bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, e.Name())))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(needle)) {
			return true
		}
	}
	return false
}

// A deletion too small to free a page leaves its bytes in the file like any other, so the clear
// has to say so whether or not there is space to get back.
func TestASmallClearStillSaysItsDataIsInTheFile(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataDir)
	dbDir := filepath.Join(dataDir, "assaio")
	if err := os.MkdirAll(dbDir, 0o750); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dbDir, "assaio.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Insert(context.Background(), []usage.Record{
		{Tool: "codex", DedupeKey: "1", Granularity: "turn", Timestamp: time.Now(), Model: "m"},
		{Tool: "claude-code", DedupeKey: "2", Granularity: "turn", Timestamp: time.Now(), Model: "m"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		args []string
		want bool
	}{
		{"one record of many", []string{"clear", "--tool", "codex", "--yes"}, true},
		{"nothing in scope", []string{"clear", "--tool", "gemini-cli", "--yes"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := NewRootCmd()
			var out bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetArgs(tt.args)
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(out.String(), "assaio-agent compact"); got != tt.want {
				t.Errorf("names compact = %v, want %v: %q", got, tt.want, out.String())
			}
		})
	}
}
