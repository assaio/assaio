package ingest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/config"
	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/version"
)

const (
	codexWhole = codexOpening + codexActivity + codexClosing
	// codexCut stops mid-turn, so its reading gives the activity to the turn before.
	codexCut = codexOpening + codexActivity
	// codexShorter closes the same last turn as codexTailed and stops before its last call.
	codexTailed  = codexWhole + codexActivity
	codexShorter = codexWhole
)

// TestACopyOfARolloutNeverMovesActivity: a synced or backup folder under a second root holds the
// same turns, and whichever copy a pass reads, the one that goes furthest speaks for them.
func TestACopyOfARolloutNeverMovesActivity(t *testing.T) {
	did := codexTurn{edits: 1, lines: 3, calls: 2, commands: 1, writes: 1}
	settled, tailed := []codexTurn{{}, did}, []codexTurn{{}, {edits: 2, lines: 6, calls: 4, commands: 2, writes: 2}}
	tests := []struct {
		name string
		// passes maps each pass to the files written before it: "a" sorts and reads first.
		passes []map[string]string
		full   bool
		want   []codexTurn
	}{
		{"one pass, the cut copy first", []map[string]string{{"a": codexCut, "b": codexWhole}}, false, settled},
		{"one pass, the cut copy last", []map[string]string{{"a": codexWhole, "b": codexCut}}, false, settled},
		{"a cut copy appears later", []map[string]string{{"a": codexWhole}, {"b": codexCut}}, false, settled},
		{"the whole copy appears later", []map[string]string{{"a": codexCut}, {"b": codexWhole}}, false, settled},
		{"a copy with a shorter tail appears later", []map[string]string{{"a": codexTailed}, {"b": codexShorter}}, false, tailed},
		{"a rebuild over both, the cut copy first", []map[string]string{{"b": codexWhole}, {"a": codexCut}}, true, settled},
		{"a rebuild over both, the cut copy last", []map[string]string{{"a": codexWhole}, {"b": codexCut}}, true, settled},
		{"a rebuild over a shorter tail last", []map[string]string{{"a": codexTailed}, {"b": codexShorter}}, true, tailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			sources := config.Sources{Codex: []string{filepath.Join(root, "a"), filepath.Join(root, "b")}}
			st := openStore(t)
			for i, files := range tt.passes {
				for name, body := range files {
					write(t, filepath.Join(root, name, "2026", "07", "01", "rollout-x-c1.jsonl"), body)
				}
				if _, err := Run(context.Background(), t.TempDir(), st, sources, nil, Options{Full: tt.full && i > 0}); err != nil {
					t.Fatal(err)
				}
			}
			wantCodexTurns(t, st, tt.want...)
			wantSplitsToAddUp(t, st)
		})
	}
}

// TestARebuildThatMissesTheWholeLogKeepsItsTurns: a cut copy is all this pass can read, and the turn
// after its last one is already stored.
func TestARebuildThatMissesTheWholeLogKeepsItsTurns(t *testing.T) {
	did := codexTurn{edits: 1, lines: 3, calls: 2, commands: 1, writes: 1}
	for _, gone := range []bool{false, true} {
		root := t.TempDir()
		a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
		whole := filepath.Join(a, "2026", "07", "01", "rollout-x-c1.jsonl")
		st := openStore(t)
		run := func(full bool, roots ...string) {
			t.Helper()
			if _, err := Run(context.Background(), t.TempDir(), st, config.Sources{Codex: roots}, nil, Options{Full: full}); err != nil {
				t.Fatal(err)
			}
		}
		write(t, whole, codexWhole)
		run(false, a)
		write(t, filepath.Join(b, "2026", "07", "01", "rollout-x-c1.jsonl"), codexCut)
		if gone {
			if err := os.Remove(whole); err != nil {
				t.Fatal(err)
			}
		}
		run(true, b)
		wantCodexTurns(t, st, codexTurn{}, did)
	}
}

// TestASessionIDThatChangesMidRolloutKeepsTheTurnOrder: the id is part of a turn's key, so the turn
// after a change is not the next key of the one before it.
func TestASessionIDThatChangesMidRolloutKeepsTheTurnOrder(t *testing.T) {
	root := t.TempDir()
	rollout := filepath.Join(root, "2026", "07", "01", "rollout-x-c1.jsonl")
	st := openStore(t)
	renamed := strings.Replace(strings.SplitAfter(codexOpening, "\n")[0], `"id":"c1"`, `"id":"c2"`, 1)
	for _, body := range []string{codexCut, codexCut + renamed + codexClosing} {
		write(t, rollout, body)
		if _, err := Run(context.Background(), t.TempDir(), st, config.Sources{Codex: []string{root}}, nil, Options{}); err != nil {
			t.Fatal(err)
		}
	}
	wantCodexTurns(t, st, codexTurn{}, codexTurn{edits: 1, lines: 3, calls: 2, commands: 1, writes: 1})
}

// TestAGrowingRolloutAnswersForItsOwnLastTurn: naming a patch call drops the ones derived from
// events, so a longer reading of the same file can total less and still be the right one.
func TestAGrowingRolloutAnswersForItsOwnLastTurn(t *testing.T) {
	const (
		execCall = `{"type":"response_item","payload":{"type":"custom_tool_call","status":"completed","call_id":"eN","name":"exec","input":"x"}}` + "\n"
		patch    = `{"type":"event_msg","payload":{"type":"patch_apply_end","call_id":"pN","success":true,"changes":{"/x/a.go":{"type":"update","unified_diff":"@@ -1,2 +1,3 @@\n l\n+a\n l2"}}}}` + "\n"
		named    = `{"type":"response_item","payload":{"type":"custom_tool_call","status":"completed","call_id":"nN","name":"apply_patch","input":"x"}}` + "\n"
	)
	numbered := func(s, n string) string { return strings.ReplaceAll(s, `N"`, n+`"`) }
	one := execCall + patch
	body := codexOpening + numbered(one, "1") + numbered(one, "2") + numbered(one, "3")
	root := t.TempDir()
	st := openStore(t)
	for _, b := range []string{body, body + numbered(named, "4") + numbered(patch, "4")} {
		write(t, filepath.Join(root, "2026", "07", "01", "rollout-x-c1.jsonl"), b)
		ingestRoots(t, st, root)
	}
	wantCodexTurns(t, st, codexTurn{edits: 4, lines: 4, calls: 4, commands: 3, writes: 1})
}

// TestACorrectedRuleReachesALogReadLate: the new build's first pass misses the second root, so the
// pass that reads it is an ordinary one.
func TestACorrectedRuleReachesALogReadLate(t *testing.T) {
	was := version.Version
	t.Cleanup(func() { version.Version = was })
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	other := strings.Replace(codexOpening, `"id":"c1"`, `"id":"c0"`, 1)
	write(t, filepath.Join(a, "2026", "07", "01", "rollout-x-c0.jsonl"), other)
	write(t, filepath.Join(b, "2026", "07", "01", "rollout-x-c1.jsonl"), codexCut)
	st := openStore(t)
	version.Version = "v1"
	ingestRoots(t, st, a, b)
	recs, err := st.Export(context.Background(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	for i := range recs {
		recs[i].LinesAdded += 500
	}
	if _, _, err := st.InsertLocal(context.Background(), recs); err != nil {
		t.Fatal(err)
	}
	version.Version = "v2"
	ingestRoots(t, st, a)
	ingestRoots(t, st, a, b)
	wantCodexTurns(t, st, codexTurn{}, codexTurn{edits: 1, lines: 3, calls: 2, commands: 1, writes: 1})
}

func ingestRoots(t *testing.T, st *store.Store, roots ...string) {
	t.Helper()
	if _, err := Run(context.Background(), t.TempDir(), st, config.Sources{Codex: roots}, nil, Options{}); err != nil {
		t.Fatal(err)
	}
}

// wantSplitsToAddUp fails when a stored row's purpose columns do not sum to its tool calls, the
// invariant a team server refuses a push over.
func wantSplitsToAddUp(t *testing.T, st *store.Store) {
	t.Helper()
	recs, err := st.Export(context.Background(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	for i := range recs {
		r := &recs[i]
		if sum := r.ToolReads + r.ToolSearches + r.ToolCommands + r.ToolWrites + r.ToolOther; sum != r.ToolCalls {
			t.Errorf("%s: the purpose columns sum to %d of %d calls", r.DedupeKey, sum, r.ToolCalls)
		}
	}
}
