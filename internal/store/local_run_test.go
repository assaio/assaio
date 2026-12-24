package store

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/usage"
)

// carrier is one file's copy of the turn liveTurn describes.
type carrier struct {
	session      string
	reads, lines int64
}

func (c carrier) record() usage.Record {
	r := liveTurn(c.reads, 0, c.lines)
	r.SessionID = c.session
	r.Timestamp = time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)
	return r
}

// offerAll runs one pass over recs, one file each, and reports what it changed.
func offerAll(t *testing.T, st *Store, rebuild bool, recs ...usage.Record) Restated {
	t.Helper()
	ctx := context.Background()
	run := st.NewLocalRun(rebuild)
	for i := range recs {
		if _, err := run.Insert(ctx, recs[i:i+1]); err != nil {
			t.Fatal(err)
		}
	}
	w, err := run.Restated(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestAPassSettlesATurnBySayingWhichFilesItReads(t *testing.T) {
	owner, fork := carrier{"s1", 4, 3}, carrier{"s2", 4, 0}
	twin := carrier{"s1", 1, 0}
	tests := []struct {
		name         string
		stored       carrier
		rebuild      bool
		offers       []carrier
		reads, lines int64
		wantLowered  int
	}{
		{"a rebuild, the owner first", carrier{"s1", 9, 99}, true, []carrier{owner, fork}, 4, 3, 1},
		{"a rebuild, the fork first", carrier{"s1", 9, 99}, true, []carrier{fork, owner}, 4, 3, 1},
		{"a rebuild over two files of one session", carrier{"s1", 9, 99}, true, []carrier{twin, owner}, 4, 3, 1},
		{"a rebuild that finds what is stored, the cut copy first", owner, true, []carrier{twin, owner}, 4, 3, 0},
		{"a rebuild that finds what is stored, the cut copy last", owner, true, []carrier{owner, twin}, 4, 3, 0},
		{"a rebuild with only the cut copy left", owner, true, []carrier{fork}, 4, 0, 1},
		{"a partial pass over the fork", owner, false, []carrier{fork}, 4, 3, 0},
		{"a partial pass over a second file of the session", owner, false, []carrier{twin}, 4, 3, 0},
		{"a partial pass that completes the row", fork, false, []carrier{owner}, 4, 3, 0},
		{"each column keeps its own larger value", carrier{"s1", 1, 30}, false, []carrier{fork}, 4, 30, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := openTempStore(t)
			if w := offerAll(t, st, true, tt.stored.record()); w != (Restated{}) {
				t.Fatalf("a first insert reports %+v", w)
			}
			var recs []usage.Record
			for _, o := range tt.offers {
				recs = append(recs, o.record())
			}
			w := offerAll(t, st, tt.rebuild, recs...)
			reads, _, lines := storedTurn(t, st)
			if reads != tt.reads || lines != tt.lines {
				t.Errorf("stored = (reads %d, lines %d), want (%d, %d)", reads, lines, tt.reads, tt.lines)
			}
			if w.Lowered != tt.wantLowered || w.Identity != (IdentityChanges{}) {
				t.Errorf("restated = %+v, want lowered %d and no identity change", w, tt.wantLowered)
			}
		})
	}
}

// TestEveryActivityColumnReplacesAndMerges: the statement binds forty-three numbered arguments, so
// one out of place would store a count under another's name.
func TestEveryActivityColumnReplacesAndMerges(t *testing.T) {
	stored := make([]int64, 13)
	for i := range stored {
		stored[i] = 50
	}
	offered := []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}
	larger := []int64{101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 112, 113}
	tests := []struct {
		name        string
		rebuild     bool
		offers      []int64
		want        []int64
		wantLowered int
	}{
		{"a rebuild replaces", true, offered, offered, 1},
		{"a partial pass keeps the larger", false, offered, stored, 0},
		{"a partial pass takes the larger", false, larger, larger, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := openTempStore(t)
			offerAll(t, st, true, withActivity(stored))
			w := offerAll(t, st, tt.rebuild, withActivity(tt.offers))
			rows, err := st.storedRows(context.Background(), []usage.Record{withActivity(stored)})
			if err != nil {
				t.Fatal(err)
			}
			row := rows[recordKey{"claude-code", "k1"}]
			if !slices.Equal(row.counters[:], tt.want) || w.Lowered != tt.wantLowered {
				t.Fatalf("stored activity = %v, lowered %d; want %v, %d", row.counters, w.Lowered, tt.want, tt.wantLowered)
			}
		})
	}
}

func withActivity(n []int64) usage.Record {
	r := carrier{"s1", 0, 0}.record()
	r.LinesAdded, r.LinesRemoved, r.ReworkLines = n[0], n[1], n[2]
	r.Edits, r.ToolCalls, r.Rejected, r.Compactions = n[3], n[4], n[5], n[6]
	r.ToolReads, r.ToolSearches, r.ToolCommands = n[7], n[8], n[9]
	r.ToolWrites, r.ToolOther, r.ToolErrors = n[10], n[11], n[12]
	return r
}
