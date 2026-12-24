package store

import (
	"context"
	"testing"

	"github.com/assaio/assaio/internal/usage"
)

// split is one turn's tool calls and the purpose columns that divide them.
type split struct{ calls, reads, searches, commands, writes, other int64 }

func (s split) sum() int64 { return s.reads + s.searches + s.commands + s.writes + s.other }

func (s split) record(tool string) usage.Record {
	r := carrier{"s1", 0, 0}.record()
	r.Tool, r.ToolCalls = tool, s.calls
	r.ToolReads, r.ToolSearches, r.ToolCommands, r.ToolWrites, r.ToolOther = s.reads, s.searches, s.commands, s.writes, s.other
	return r
}

func storedSplit(t *testing.T, st *Store, tool string) split {
	t.Helper()
	var s split
	err := st.db.QueryRowContext(context.Background(), `
        SELECT tool_calls, tool_reads, tool_searches, tool_commands, tool_writes, tool_other
        FROM usage_record WHERE tool = ? AND dedupe_key = 'k1'`, tool).
		Scan(&s.calls, &s.reads, &s.searches, &s.commands, &s.writes, &s.other)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestAPartialPassMovesAReclassifiedCall: a call classed differently leaves its old purpose column
// where one file owns the turn. Claude Code keeps each column's larger value, since the offer may
// come from a cut copy.
func TestAPartialPassMovesAReclassifiedCall(t *testing.T) {
	stored := split{calls: 3, commands: 1, other: 2}
	offered := split{calls: 3, searches: 1, commands: 1, writes: 1}
	tests := []struct {
		tool        string
		want        split
		wantLowered int
	}{
		{"agy", offered, 1},
		{"codex", offered, 1},
		{claudeCodeTool, split{calls: 3, searches: 1, commands: 1, writes: 1, other: 2}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			st := openTempStore(t)
			offerAll(t, st, true, stored.record(tt.tool))
			w := offerAll(t, st, false, offered.record(tt.tool))
			got := storedSplit(t, st, tt.tool)
			if got != tt.want || w.Lowered != tt.wantLowered {
				t.Errorf("stored = %+v, lowered %d; want %+v, %d", got, w.Lowered, tt.want, tt.wantLowered)
			}
			if tt.tool != claudeCodeTool && got.sum() != got.calls {
				t.Errorf("the purpose columns sum to %d of %d calls", got.sum(), got.calls)
			}
		})
	}
}

// TestNoPartialPassLowersATokenCount: the counters of a turn one file owns are replaced, the
// vendor's own figures beside them are not.
func TestNoPartialPassLowersATokenCount(t *testing.T) {
	const columns = `input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens, cache_write_1h`
	withTokens := func(tool string, n int64) usage.Record {
		r := split{calls: n, commands: n}.record(tool)
		r.InputTokens, r.OutputTokens, r.CacheReadTokens = n+1, n+2, n+3
		r.CacheWriteTokens, r.ReasoningTokens, r.CacheWrite1hTokens = n+4, n+1, n+2
		return r
	}
	for _, tool := range []string{"agy", "codex"} {
		t.Run(tool, func(t *testing.T) {
			st := openTempStore(t)
			offerAll(t, st, true, withTokens(tool, 50))
			offerAll(t, st, false, withTokens(tool, 5))
			var got [6]int64
			err := st.db.QueryRowContext(context.Background(), `SELECT `+columns+` FROM usage_record`).
				Scan(&got[0], &got[1], &got[2], &got[3], &got[4], &got[5])
			if err != nil {
				t.Fatal(err)
			}
			if want := [6]int64{51, 52, 53, 54, 51, 52}; got != want {
				t.Errorf("%s = %v, want %v", columns, got, want)
			}
			if calls := storedSplit(t, st, tool).calls; calls != 5 {
				t.Errorf("tool calls = %d, want the re-read's 5", calls)
			}
		})
	}
}

// TestTwoFilesWithOneKeySettleAtTheLargerFigures: only the first offer of a pass replaces, so a
// second copy of a file cannot make the row depend on which is read last.
func TestTwoFilesWithOneKeySettleAtTheLargerFigures(t *testing.T) {
	whole, cut := split{calls: 4, reads: 1, commands: 3}, split{calls: 2, reads: 1, commands: 1}
	for _, tool := range []string{"agy", "codex"} {
		for name, order := range map[string][]split{"the cut copy last": {whole, cut}, "the cut copy first": {cut, whole}} {
			t.Run(tool+"/"+name, func(t *testing.T) {
				st := openTempStore(t)
				offerAll(t, st, true, split{calls: 9, commands: 9}.record(tool))
				w := offerAll(t, st, false, order[0].record(tool), order[1].record(tool))
				if got := storedSplit(t, st, tool); got != whole || w.Lowered != 1 {
					t.Errorf("stored = %+v, lowered %d; want %+v, 1", got, w.Lowered, whole)
				}
			})
		}
	}
}
