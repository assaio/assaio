package ingest

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/config"
	"github.com/assaio/assaio/internal/store"
)

const (
	codexOpening = `{"type":"session_meta","payload":{"id":"c1","cwd":"/x","timestamp":"2026-07-01T09:00:00Z"}}` + "\n" +
		`{"type":"turn_context","payload":{"model":"gpt-5.1"}}` + "\n" +
		`{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100,"cached_input_tokens":0,"output_tokens":50,"reasoning_output_tokens":0,"total_tokens":150}}}}` + "\n"
	codexActivity = `{"type":"response_item","payload":{"type":"custom_tool_call","id":"ctc1","status":"completed","call_id":"call_1","name":"exec","input":"pwd"}}` + "\n" +
		`{"type":"event_msg","payload":{"type":"patch_apply_end","call_id":"call_2","success":true,"changes":{"/x/a.go":{"type":"update","unified_diff":"@@ -1,2 +1,5 @@\n line1\n+a\n+b\n+c\n line2"}}}}` + "\n"
	codexClosing = `{"timestamp":"2026-07-01T09:05:00Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":300,"cached_input_tokens":0,"output_tokens":90,"reasoning_output_tokens":0,"total_tokens":390}}}}` + "\n"
)

// codexTurn is what one stored Codex turn counts, in the order the rollout closed them.
type codexTurn struct{ edits, lines, calls, commands, writes int64 }

// TestACodexSessionReadMidTurnCountsItsActivityOnce: the parser gives activity after the last
// token_count to the last closed turn, and to the next one once that closes. The pass over the grown
// file is not a rebuild, so it is the plain one that has to move it.
func TestACodexSessionReadMidTurnCountsItsActivityOnce(t *testing.T) {
	home := t.TempDir()
	rollout := filepath.Join(home, ".codex", "sessions", "2026", "07", "01", "rollout-x-c1.jsonl")
	st := openStore(t)
	did := codexTurn{edits: 1, lines: 3, calls: 2, commands: 1, writes: 1}

	write(t, rollout, codexOpening+codexActivity)
	ingestCodex(t, st, home)
	wantCodexTurns(t, st, did)

	write(t, rollout, codexOpening+codexActivity+codexClosing)
	wantPlainCodexPass(t, st, rollout)
	if r := ingestCodex(t, st, home); r.Records != 2 || r.Inserted != 1 || r.Lowered != 1 {
		t.Errorf("records = %d, inserted = %d, lowered = %d; want 2, 1 and 1", r.Records, r.Inserted, r.Lowered)
	}
	wantCodexTurns(t, st, codexTurn{}, did)
}

func ingestCodex(t *testing.T, st *store.Store, home string) Result {
	t.Helper()
	results, err := Run(context.Background(), home, st, config.Sources{}, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for i := range results {
		if results[i].Tool == "codex" {
			return results[i]
		}
	}
	t.Fatal("no codex result")
	return Result{}
}

// wantPlainCodexPass fails unless the next pass over rollout reads it and is not a rebuild.
func wantPlainCodexPass(t *testing.T, st *store.Store, rollout string) {
	t.Helper()
	ctx := context.Background()
	sk, err := newSkipper(ctx, st, false)
	if err != nil {
		t.Fatal(err)
	}
	in := fileInput(rollout, "codex")
	rebuild, blocker, err := sk.startsRebuild(ctx, st, "codex", []input{in})
	if err != nil {
		t.Fatal(err)
	}
	if rebuild || blocker != "" || sk.skip(in) {
		t.Fatalf("rebuild = %t, blocker = %q, skipped = %t; want a plain pass that reads the file", rebuild, blocker, sk.skip(in))
	}
}

func wantCodexTurns(t *testing.T, st *store.Store, want ...codexTurn) {
	t.Helper()
	recs, err := st.Export(context.Background(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	got := make([]codexTurn, 0, len(recs))
	for i := range recs {
		r := &recs[i]
		got = append(got, codexTurn{r.Edits, r.LinesAdded, r.ToolCalls, r.ToolCommands, r.ToolWrites})
	}
	if !slices.Equal(got, want) {
		t.Errorf("stored turns {edits lines calls commands writes} = %v, want %v", got, want)
	}
}

// TestABlockedCodexRebuildNamesNoBlocker: every pass over a Codex rollout replaces what it reads,
// so a rebuild that an unreadable file blocks lowers nothing less than one that is not blocked.
func TestABlockedCodexRebuildNamesNoBlocker(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".codex", "sessions", "2026", "07", "01")
	read, locked := filepath.Join(dir, "rollout-x-c1.jsonl"), filepath.Join(dir, "rollout-x-c2.jsonl")
	write(t, read, codexOpening+codexActivity+codexClosing)
	write(t, locked, strings.Replace(codexOpening, `"id":"c1"`, `"id":"c2"`, 1))
	st := openStore(t)
	ingestCodex(t, st, home)

	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o600) })
	if f, err := os.Open(filepath.Clean(locked)); err == nil {
		_ = f.Close()
		t.Skip("this user reads a file with no permission bits")
	}
	results, err := Run(context.Background(), home, st, config.Sources{}, nil, Options{Full: true})
	if err != nil {
		t.Fatal(err)
	}
	for i := range results {
		if r := &results[i]; r.Tool == "codex" && r.Blocker != "" {
			t.Errorf("blocker = %q, want none for a source one file carries", r.Blocker)
		}
	}
}
