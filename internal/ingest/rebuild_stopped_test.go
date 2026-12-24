package ingest

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/parser/claude"
	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/usage"
)

type parseAll = func(io.Reader) ([]usage.Record, []usage.Step, int, error)

// carrierPass ingests the two carriers under dir through one ingest path, reading the second with
// second.
type carrierPass func(ctx context.Context, st *store.Store, sk *skipper, dir string, second parseAll) (Result, error)

// filesPass and dirsPass read the cut copy with the real parser before they reach the complete one.
func filesPass(ctx context.Context, st *store.Store, sk *skipper, dir string, second parseAll) (Result, error) {
	calls := 0
	s := source{
		tool: claudeTool, files: []string{filepath.Join(dir, "a", "t.jsonl"), filepath.Join(dir, "b", "t.jsonl")},
		parse: func(r io.Reader) ([]usage.Record, []usage.Step, int, error) {
			if calls++; calls == 2 {
				return second(r)
			}
			return claude.ParseAll(r)
		},
	}
	return ingestSource(ctx, st, sk, s, newProjectCache(nil), time.Time{})
}

func dirsPass(ctx context.Context, st *store.Store, sk *skipper, dir string, second parseAll) (Result, error) {
	whole := filepath.Join(dir, "b")
	s := dirSource{
		tool: claudeTool, dirs: []string{filepath.Join(dir, "a"), whole},
		parse: func(d string) ([]usage.Record, int, error) {
			parse := second
			if d != whole {
				parse = claude.ParseAll
			}
			recs, _, skipped, err := parseFile(filepath.Join(d, "t.jsonl"), parse)
			return recs, skipped, err
		},
	}
	return ingestDirs(ctx, st, sk, s, newProjectCache(nil), time.Time{})
}

// TestTheNextPassFinishesAStoppedRebuild: the cut copy is read first and lowers the row, and the
// complete transcript behind it is never read.
func TestTheNextPassFinishesAStoppedRebuild(t *testing.T) {
	paths := []struct {
		name string
		pass carrierPass
	}{{"files", filesPass}, {"directories", dirsPass}}
	stops := []struct {
		name   string
		cancel bool
	}{{"cancelled between two carriers", true}, {"the second carrier fails to read", false}}
	for _, p := range paths {
		for _, stop := range stops {
			t.Run(p.name+"/"+stop.name, func(t *testing.T) {
				dir := t.TempDir()
				write(t, filepath.Join(dir, "a", "t.jsonl"), forSession("s2", originTurn))
				write(t, filepath.Join(dir, "b", "t.jsonl"), forSession("s1", originTurn+editResult))
				st := openStore(t)
				pass := func(ctx context.Context, full bool, second parseAll) error {
					sk, err := newSkipper(context.Background(), st, full)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := p.pass(ctx, st, sk, dir, second); err != nil {
						return err
					}
					return sk.flush(ctx, st, time.Now())
				}
				if err := pass(context.Background(), false, claude.ParseAll); err != nil {
					t.Fatal(err)
				}

				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				err := pass(ctx, true, func(r io.Reader) ([]usage.Record, []usage.Step, int, error) {
					if stop.cancel {
						cancel()
						return claude.ParseAll(r)
					}
					return nil, nil, 0, errors.New("read: input/output error")
				})
				if stop.cancel != errors.Is(err, context.Canceled) {
					t.Fatalf("the stopped rebuild returned %v", err)
				}
				if got := storedLines(t, st); got != 0 {
					t.Fatalf("lines after the stopped rebuild = %d, want the cut copy's 0", got)
				}

				if err := pass(context.Background(), false, claude.ParseAll); err != nil {
					t.Fatal(err)
				}
				if got := storedLines(t, st); got != 3 {
					t.Errorf("lines after the next plain pass = %d, want 3", got)
				}
			})
		}
	}
}

// unreadable is a way a transcript can be on disk and yield nothing.
type unreadable struct {
	name string
	// hide makes path unreadable and returns what undoes it, leaving its size and time as they were.
	hide func(t *testing.T, path string) (restore func())
	// lines is what the store holds while the transcript is hidden: a refused open is known before
	// anything is written, a failed read is not.
	lines int64
	// unchanged is how many of the two transcripts the pass after skips: one that failed during a
	// rebuild is read again, one that kept its rows needs no second read.
	unchanged int
}

func TestAnUnreadableCarrierIsNotLost(t *testing.T) {
	tests := []unreadable{
		{"it cannot be opened", denyReading, 3, 2},
		{"it opens and cannot be read", swapForDirectory, 0, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			dir := projectDir(filepath.Join(home, ".claude"))
			whole := filepath.Join(dir, "b.jsonl")
			write(t, filepath.Join(dir, "a.jsonl"), forSession("s2", originTurn))
			write(t, whole, forSession("s1", originTurn+editResult))
			st := openStore(t)
			runClaude(t, st, home, Options{})

			restore := tt.hide(t, whole)
			r := runClaude(t, st, home, Options{Full: true})
			if got := storedLines(t, st); got != tt.lines || r.Failed != 1 {
				t.Errorf("while hidden: lines = %d, failed = %d; want %d, 1", got, r.Failed, tt.lines)
			}
			restore()
			r = runClaude(t, st, home, Options{})
			wantFigures(t, st, &r, 3, 0)
			if r.Unchanged != tt.unchanged {
				t.Errorf("unchanged = %d, want %d", r.Unchanged, tt.unchanged)
			}
		})
	}
}

func denyReading(t *testing.T, path string) func() {
	t.Helper()
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	restore := func() {
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if f, err := os.Open(path); err == nil { //nolint:gosec // a path this test made
		_ = f.Close()
		restore()
		t.Skip("file permissions do not deny this user reading")
	}
	return restore
}

func swapForDirectory(t *testing.T, path string) func() {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	aside := path + ".aside"
	if err := errors.Join(os.Rename(path, aside), os.Mkdir(path, 0o750)); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := errors.Join(os.Remove(path), os.Rename(aside, path), os.Chtimes(path, fi.ModTime(), fi.ModTime())); err != nil {
			t.Fatal(err)
		}
	}
}
