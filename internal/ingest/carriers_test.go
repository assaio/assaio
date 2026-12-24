package ingest

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/config"
	"github.com/assaio/assaio/internal/store"
)

const (
	// originTurn is one response and the edit result that counts its three added lines.
	originTurn = `{"type":"assistant","uuid":"o1","timestamp":"2026-07-01T10:00:00Z","sessionId":"%S","message":{"id":"msg_shared","model":"claude-x","content":[{"type":"tool_use","id":"t1","name":"Edit","input":{"file_path":"/x/a.go"}}],"usage":{"input_tokens":10,"output_tokens":20}}}` + "\n"
	editResult = `{"type":"user","uuid":"o2","timestamp":"2026-07-01T10:00:05Z","sessionId":"%S","toolUseResult":{"filePath":"/x/a.go","structuredPatch":[{"lines":["+a","+b","+c"]}]},"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1"}]}}` + "\n"
)

// TestAForkedTranscriptNeitherLowersNorRestatesItsOrigin: file names order the walk, so each case
// runs with the cut transcript read last and read first.
func TestAForkedTranscriptNeitherLowersNorRestatesItsOrigin(t *testing.T) {
	tests := []struct {
		name           string
		whole, cut     string
		wholeID, cutID string
	}{
		{"a fork under a new session, read last", "a.jsonl", "b.jsonl", "s1", "s2"},
		{"a fork under a new session, read first", "b.jsonl", "a.jsonl", "s1", "s2"},
		{"a second file of the same session, read last", "a.jsonl", "b.jsonl", "s1", "s1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			home := t.TempDir()
			dir := filepath.Join(home, ".claude", "projects", "-home-dev-app")
			earlier := `{"type":"assistant","uuid":"e1","timestamp":"2026-07-01T09:59:00Z","sessionId":"%S","message":{"id":"msg_` + tt.cut + `","model":"claude-x","usage":{"input_tokens":1,"output_tokens":1}}}` + "\n"
			write(t, filepath.Join(dir, tt.whole), forSession(tt.wholeID, originTurn+editResult))
			// The opening line shifts every step after it, as a fork's own preamble does.
			write(t, filepath.Join(dir, tt.cut), forSession(tt.cutID, earlier+originTurn))
			st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = st.Close() }()

			for _, pass := range []string{"the first ingest", "a repeat"} {
				results, err := Run(ctx, home, st, config.Sources{}, nil, Options{})
				if err != nil {
					t.Fatal(err)
				}
				r := results[0]
				if r.Lowered != 0 || r.Identity != (store.IdentityChanges{}) || r.StepsChanged != 0 {
					t.Errorf("%s reports a restatement of rows it wrote itself: lowered=%d identity=%+v steps=%d",
						pass, r.Lowered, r.Identity, r.StepsChanged)
				}
				if got := storedLines(t, st); got != 3 {
					t.Errorf("lines after %s = %d, want 3", pass, got)
				}
			}
			full, err := Run(ctx, home, st, config.Sources{}, nil, Options{Full: true})
			if err != nil {
				t.Fatal(err)
			}
			if r := full[0]; r.Lowered != 0 || r.Identity != (store.IdentityChanges{}) || r.StepsChanged != 0 {
				t.Errorf("a full re-read of unchanged files reports lowered=%d identity=%+v steps=%d",
					r.Lowered, r.Identity, r.StepsChanged)
			}
			if got := storedLines(t, st); got != 3 {
				t.Errorf("lines after a full re-read = %d, want 3", got)
			}
		})
	}
}

// TestWhichCarriersAPassReadsDecidesWhatItMayLower: a pass over every transcript settles a turn at
// the largest figure on disk, in either order and under either session id, which is how a corrected
// rule lowers a stored one. A pass over some of them cannot tell a correction from a cut copy.
func TestWhichCarriersAPassReadsDecidesWhatItMayLower(t *testing.T) {
	inflated := strings.Replace(editResult, `"+c"`, `"+c"`+strings.Repeat(`,"+x"`, 96), 1)
	later := `{"type":"assistant","uuid":"z1","timestamp":"2026-07-01T12:00:00Z","sessionId":"%S","message":{"id":"msg_later","model":"claude-x","usage":{"input_tokens":1,"output_tokens":1}}}` + "\n"
	carriers := []struct {
		name           string
		whole, cut     string
		wholeID, cutID string
	}{
		{"the cut copy first, another session", "b.jsonl", "a.jsonl", "s1", "s2"},
		{"the cut copy last, another session", "a.jsonl", "b.jsonl", "s1", "s2"},
		{"the cut copy first, one session", "b.jsonl", "a.jsonl", "s1", "s1"},
		{"the cut copy last, one session", "a.jsonl", "b.jsonl", "s1", "s1"},
	}
	steps := []struct {
		name string
		// stored is the edit result as the store first reads it; the disk then holds editResult.
		stored string
		// touchCut appends to the cut copy, leaving the whole transcript unchanged.
		touchCut, full bool
		wantLines      int64
		wantLowered    int
	}{
		{"a full pass lowers an inflated figure to what is on disk", inflated, false, true, 3, 1},
		{"a plain pass over the cut copy alone lowers nothing", editResult, true, false, 3, 0},
	}
	for _, c := range carriers {
		for _, step := range steps {
			t.Run(c.name+"/"+step.name, func(t *testing.T) {
				home := t.TempDir()
				dir := filepath.Join(home, ".claude", "projects", "-home-dev-app")
				whole, cut := filepath.Join(dir, c.whole), filepath.Join(dir, c.cut)
				st := openStore(t)
				write(t, whole, forSession(c.wholeID, originTurn+step.stored))
				if step.touchCut {
					write(t, cut, forSession(c.cutID, originTurn))
					runClaude(t, st, home, Options{})
					write(t, cut, forSession(c.cutID, originTurn+later))
				} else {
					runClaude(t, st, home, Options{})
					write(t, cut, forSession(c.cutID, originTurn))
					write(t, whole, forSession(c.wholeID, originTurn+editResult))
				}
				r := runClaude(t, st, home, Options{Full: step.full})
				if got := storedLines(t, st); got != step.wantLines {
					t.Errorf("lines = %d, want %d", got, step.wantLines)
				}
				if r.Lowered != step.wantLowered {
					t.Errorf("lowered = %d, want %d", r.Lowered, step.wantLowered)
				}
			})
		}
	}
}

func forSession(id, body string) string {
	return strings.ReplaceAll(body, "%S", id)
}

func storedLines(t *testing.T, st *store.Store) int64 {
	t.Helper()
	rows, err := st.Usage(context.Background(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for i := range rows {
		total += rows[i].LinesAdded
	}
	return total
}
