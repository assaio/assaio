package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackfillReportsCounts(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".claude", "projects", "-x")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	body := `{"type":"assistant","uuid":"a1","timestamp":"2026-07-01T10:00:00Z","sessionId":"s1","message":{"model":"claude-opus-4-5","usage":{"input_tokens":10,"output_tokens":20,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", home)        // Unix
	t.Setenv("USERPROFILE", home) // Windows
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"backfill"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "claude-code") || !strings.Contains(out.String(), "inserted") {
		t.Fatalf("backfill output = %q", out.String())
	}
}

// TestBackfillSaysWhenAFullPassCouldLowerNothing: the transcript under the default root is not read
// by a pass over another config root, so that pass cannot be the rebuild --full asks for.
func TestBackfillSaysWhenAFullPassCouldLowerNothing(t *testing.T) {
	home, other := t.TempDir(), t.TempDir()
	const turn = `{"type":"assistant","uuid":"a1","timestamp":"2026-07-01T10:00:00Z","sessionId":"s1","message":{"model":"claude-opus-4-5","usage":{"input_tokens":10,"output_tokens":20}}}` + "\n"
	first := filepath.Join(home, ".claude", "projects", "-x", "s.jsonl")
	for _, path := range []string{first, filepath.Join(other, "projects", "-x", "t.jsonl")} {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(turn), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	run := func(args ...string) string {
		t.Helper()
		root := NewRootCmd()
		var out, notes bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&notes)
		root.SetArgs(args)
		if err := root.Execute(); err != nil {
			t.Fatal(err)
		}
		return notes.String()
	}
	if notes := run("backfill", "--full"); strings.Contains(notes, "could not lower") {
		t.Fatalf("a full pass over the only root says it was blocked: %q", notes)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", other)
	notes := run("backfill", "--full")
	for _, want := range []string{"claude-code: this pass could not lower stored activity counts (lines, edits, tool calls and compactions)", first, "backfill --full"} {
		if !strings.Contains(notes, want) {
			t.Errorf("notes miss %q: %q", want, notes)
		}
	}
}
