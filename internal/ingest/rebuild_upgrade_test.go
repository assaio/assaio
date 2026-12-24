package ingest

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/config"
	"github.com/assaio/assaio/internal/store"
)

// TestTheFirstPassAfterAnUpgradeStillKnowsTheOtherRoot: the migration that makes every transcript
// be read again must leave the store knowing they exist, or a pass over one config root would
// count as covering the source and lower what the other root's transcripts stored.
func TestTheFirstPassAfterAnUpgradeStillKnowsTheOtherRoot(t *testing.T) {
	tests := []struct{ name, second string }{
		{"the second root holds a cut copy of the same turn", forSession("s1", originTurn)},
		{"the second root holds another session", forSession("s2", appendedTurn)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			home, other := t.TempDir(), t.TempDir()
			whole := filepath.Join(projectDir(filepath.Join(home, ".claude")), "a.jsonl")
			write(t, whole, forSession("s1", originTurn+inflatedResult))
			write(t, filepath.Join(projectDir(other), "b.jsonl"), tt.second)
			path := filepath.Join(t.TempDir(), "t.db")

			pass := func(opts Options) (Result, int64) {
				t.Helper()
				st, err := store.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = st.Close() }()
				results, err := Run(ctx, home, st, config.Sources{}, nil, opts)
				if err != nil {
					t.Fatal(err)
				}
				return results[0], storedLines(t, st)
			}
			if _, lines := pass(Options{}); lines != 99 {
				t.Fatalf("lines = %d before the upgrade, want 99", lines)
			}
			downgrade(t, path)

			t.Setenv("CLAUDE_CONFIG_DIR", other)
			r, lines := pass(Options{})
			if lines != 99 || r.Lowered != 0 || r.Blocker != whole {
				t.Errorf("first pass after the upgrade: lines = %d, lowered = %d, blocker = %q; want 99, 0 and %q",
					lines, r.Lowered, r.Blocker, whole)
			}
		})
	}
}

// TestAStoppedRebuildLeavesItsInputsKnown: a rebuild marks its inputs unread before it writes, and
// one that stops never records them again. A pass over another root must still see them.
func TestAStoppedRebuildLeavesItsInputsKnown(t *testing.T) {
	ctx := context.Background()
	home, other := t.TempDir(), t.TempDir()
	whole := filepath.Join(projectDir(filepath.Join(home, ".claude")), "a.jsonl")
	write(t, whole, forSession("s1", originTurn+editResult))
	write(t, filepath.Join(projectDir(other), "b.jsonl"), forSession("s1", originTurn))
	st := openStore(t)
	runClaude(t, st, home, Options{})

	sk, err := newSkipper(ctx, st, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := startResult(ctx, st, sk, claudeTool, signAll([]string{whole}, claudeTool, fileInput), time.Time{}); err != nil {
		t.Fatal(err)
	}
	if knownPaths(t, st)[whole] {
		t.Fatal("the rebuild left its input recorded as read")
	}

	t.Setenv("CLAUDE_CONFIG_DIR", other)
	r := runClaude(t, st, home, Options{})
	wantFigures(t, st, &r, 3, 0)
	if r.Blocker != whole {
		t.Errorf("blocker = %q, want %q", r.Blocker, whole)
	}
}
