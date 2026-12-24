package ingest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
)

const appendedTurn = `{"type":"assistant","uuid":"z1","timestamp":"2026-07-01T12:00:00Z","sessionId":"%S","message":{"id":"msg_later","model":"claude-x","usage":{"input_tokens":1,"output_tokens":1}}}` + "\n"

// inflatedResult is editResult as a rule that counted too many lines would have stored it.
var inflatedResult = strings.Replace(editResult, `"+c"`, `"+c"`+strings.Repeat(`,"+x"`, 96), 1)

// projectDir is where Claude Code keeps one project's transcripts under a config root.
func projectDir(configRoot string) string {
	return filepath.Join(configRoot, "projects", "-home-dev-app")
}

// asReadByAnotherBuild restamps every watermark as an older build's, which is how an upgrade finds
// them.
func asReadByAnotherBuild(t *testing.T, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	state, err := st.IngestState(ctx, buildIdentity())
	if err != nil {
		t.Fatal(err)
	}
	entries := make([]store.IngestEntry, 0, len(state))
	for _, e := range state {
		entries = append(entries, e)
	}
	if err := st.RecordIngest(ctx, "an-older-build", time.Now(), entries); err != nil {
		t.Fatal(err)
	}
}

func forgetWatermarks(t *testing.T, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	paths, err := st.IngestPaths(ctx, claudeTool)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ForgetInputs(ctx, paths); err != nil {
		t.Fatal(err)
	}
}

func wantFigures(t *testing.T, st *store.Store, r *Result, lines int64, lowered int) {
	t.Helper()
	if got := storedLines(t, st); got != lines || r.Lowered != lowered {
		t.Errorf("lines = %d, lowered = %d; want %d, %d", got, r.Lowered, lines, lowered)
	}
}

// TestAPassOverOneConfigRootLowersNothingAnotherHolds: the cut copy is all the second root has, and
// the complete transcript is on disk under the first.
func TestAPassOverOneConfigRootLowersNothingAnotherHolds(t *testing.T) {
	tests := []struct {
		name     string
		upgraded bool
		passes   []Options
	}{
		{"a plain pass", false, []Options{{}, {}}},
		{"a full pass", false, []Options{{Full: true}}},
		{"a plain pass of a new build", true, []Options{{}}},
		{"a full pass once a new build has read the second root", true, []Options{{}, {Full: true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home, other := t.TempDir(), t.TempDir()
			write(t, filepath.Join(projectDir(filepath.Join(home, ".claude")), "a.jsonl"), forSession("s1", originTurn+editResult))
			write(t, filepath.Join(projectDir(other), "b.jsonl"), forSession("s1", originTurn))
			st := openStore(t)
			runClaude(t, st, home, Options{})
			if tt.upgraded {
				asReadByAnotherBuild(t, st)
			}
			t.Setenv("CLAUDE_CONFIG_DIR", other)
			for _, opts := range tt.passes {
				r := runClaude(t, st, home, opts)
				wantFigures(t, st, &r, 3, 0)
			}
		})
	}
}

// TestAPathThatLeadsNowhereIsNoPartOfAPass: discovery returns a dangling symlink like any file.
func TestAPathThatLeadsNowhereIsNoPartOfAPass(t *testing.T) {
	home := t.TempDir()
	dir := projectDir(filepath.Join(home, ".claude"))
	whole, link := filepath.Join(dir, "a.jsonl"), filepath.Join(dir, "gone.jsonl")
	write(t, whole, forSession("s1", originTurn+inflatedResult))
	if err := os.Symlink(filepath.Join(dir, "nothing-here"), link); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	st := openStore(t)
	r := runClaude(t, st, home, Options{})
	wantFigures(t, st, &r, 99, 0)

	write(t, whole, forSession("s1", originTurn+editResult))
	r = runClaude(t, st, home, Options{Full: true})
	wantFigures(t, st, &r, 3, 1)
	if r.Files != 1 || r.Failed != 0 {
		t.Errorf("files = %d, failed = %d; want the link counted as neither", r.Files, r.Failed)
	}
	if knownPaths(t, st)[link] {
		t.Error("a path that leads nowhere was recorded as read")
	}
}

func TestAnAppendedForkIsNotARebuild(t *testing.T) {
	home := t.TempDir()
	dir := projectDir(filepath.Join(home, ".claude"))
	origin, fork := filepath.Join(dir, "a.jsonl"), filepath.Join(dir, "b.jsonl")
	write(t, origin, forSession("s1", originTurn+editResult))
	write(t, fork, forSession("s2", originTurn))
	st := openStore(t)
	runClaude(t, st, home, Options{})
	if err := os.Remove(origin); err != nil {
		t.Fatal(err)
	}
	write(t, fork, forSession("s2", originTurn+appendedTurn))
	r := runClaude(t, st, home, Options{})
	wantFigures(t, st, &r, 3, 0)
	if r.Unchanged != 0 {
		t.Errorf("unchanged = %d, want the appended fork read", r.Unchanged)
	}
}

// TestAStoreThisBuildHasNotReadIsRebuiltOnce: an upgrade is how a corrected rule reaches history
// without --full, in whichever order the carriers are read, and the passes after it find nothing left.
func TestAStoreThisBuildHasNotReadIsRebuiltOnce(t *testing.T) {
	unread := []struct {
		name string
		make func(*testing.T, *store.Store)
	}{
		{"read by another build", asReadByAnotherBuild},
		{"without watermarks", forgetWatermarks},
	}
	orders := []struct{ name, whole, cut string }{
		{"the cut copy first", "b.jsonl", "a.jsonl"},
		{"the cut copy last", "a.jsonl", "b.jsonl"},
	}
	for _, u := range unread {
		for _, o := range orders {
			t.Run(u.name+"/"+o.name, func(t *testing.T) {
				home := t.TempDir()
				dir := projectDir(filepath.Join(home, ".claude"))
				write(t, filepath.Join(dir, o.whole), forSession("s1", originTurn+inflatedResult))
				write(t, filepath.Join(dir, o.cut), forSession("s2", originTurn))
				st := openStore(t)
				r := runClaude(t, st, home, Options{})
				wantFigures(t, st, &r, 99, 0)

				write(t, filepath.Join(dir, o.whole), forSession("s1", originTurn+editResult))
				u.make(t, st)
				r = runClaude(t, st, home, Options{})
				wantFigures(t, st, &r, 3, 1)

				after := runClaude(t, st, home, Options{})
				if after.Unchanged != 2 || after.Records != 0 {
					t.Errorf("the pass after read %d record(s) and left %d input(s) alone, want 0 and 2", after.Records, after.Unchanged)
				}
				for range 2 {
					full := runClaude(t, st, home, Options{Full: true})
					wantFigures(t, st, &full, 3, 0)
					if full.Identity != (store.IdentityChanges{}) || full.StepsChanged != 0 {
						t.Errorf("a full pass over unchanged files reports identity=%+v steps=%d", full.Identity, full.StepsChanged)
					}
				}
			})
		}
	}
}
