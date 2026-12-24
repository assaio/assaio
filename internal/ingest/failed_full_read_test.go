package ingest

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/parser/codex"
	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/usage"
)

// failAfter yields the first n bytes of r and then fails as a disk or a network mount would.
type failAfter struct {
	r io.Reader
	n int
}

func (f *failAfter) Read(p []byte) (int, error) {
	if f.n <= 0 {
		return 0, errors.New("input/output error")
	}
	if len(p) > f.n {
		p = p[:f.n]
	}
	k, err := f.r.Read(p)
	f.n -= k
	return k, err
}

// codexPass runs one pass over files. A positive cut makes every read stop after that many bytes.
func codexPass(t *testing.T, st *store.Store, full bool, cut int, files ...string) Result {
	t.Helper()
	ctx := context.Background()
	sk, err := newSkipper(ctx, st, full)
	if err != nil {
		t.Fatal(err)
	}
	src := source{tool: "codex", files: files, parse: func(r io.Reader) ([]usage.Record, []usage.Step, int, error) {
		if cut > 0 {
			r = &failAfter{r, cut}
		}
		return codex.ParseAll(r)
	}}
	res, err := ingestSource(ctx, st, sk, src, newProjectCache([]byte("s")), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if err := sk.flush(ctx, st, time.Now()); err != nil {
		t.Fatal(err)
	}
	return res
}

// TestAReadThatFailsUnderAFullPassIsReadAgain: --full reads a file whatever its watermark says, and
// a Codex row is replaced by what the pass read. When that read stops part way, the watermark of
// the earlier complete read must not survive it, or every later pass skips the file and keeps the
// cut figures. The second rollout stays out of the full pass so that it is no rebuild.
func TestAReadThatFailsUnderAFullPassIsReadAgain(t *testing.T) {
	dir := t.TempDir()
	rollout, outside := filepath.Join(dir, "a.jsonl"), filepath.Join(dir, "b.jsonl")
	write(t, rollout, codexOpening+codexActivity)
	write(t, outside, `{"type":"session_meta","payload":{"id":"c2"}}`+"\n")
	st := openStore(t)
	did := codexTurn{edits: 1, lines: 3, calls: 2, commands: 1, writes: 1}

	codexPass(t, st, false, 0, rollout, outside)
	wantCodexTurns(t, st, did)

	if r := codexPass(t, st, true, len(codexOpening), rollout); r.Failed != 1 || r.Lowered != 1 {
		t.Fatalf("failed = %d, lowered = %d; want the cut read to fail and lower the row", r.Failed, r.Lowered)
	}
	wantCodexTurns(t, st, codexTurn{})

	if r := codexPass(t, st, false, 0, rollout, outside); r.Unchanged != 1 {
		t.Errorf("unchanged = %d, want only the rollout outside the full pass skipped", r.Unchanged)
	}
	wantCodexTurns(t, st, did)
}
