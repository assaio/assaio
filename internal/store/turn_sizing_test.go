package store

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/usage"
)

// TestTurnSizingSplitsTurnsByToolCall: the per-model totals stay every output-producing turn,
// and the split beside them says which of those called no tool, source by source.
func TestTurnSizingSplitsTurnsByToolCall(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	at := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	turn := func(key, tool, model string, output, calls int64) usage.Record {
		return usage.Record{
			Tool: tool, SessionID: "s-" + tool, Timestamp: at, Model: model, InputTokens: 1,
			OutputTokens: output, ToolCalls: calls, DedupeKey: key, Granularity: "turn",
		}
	}
	aggregate := turn("run", "claude-code", "opus", 10, 0)
	aggregate.Granularity = "session"
	if _, err := s.Insert(ctx, []usage.Record{
		turn("a", "claude-code", "opus", 50, 0),
		turn("b", "claude-code", "opus", 50, 2),
		turn("c", "claude-code", "opus", 299, 0),
		turn("d", "claude-code", "opus", 300, 0),
		turn("e", "claude-code", "opus", 0, 1),
		turn("f", "cline", "opus", 20, 0),
		turn("g", "cline", "haiku", 20, 0),
		aggregate,
	}); err != nil {
		t.Fatal(err)
	}

	got, err := s.TurnSizing(ctx, at.Add(-time.Hour), 300)
	if err != nil {
		t.Fatal(err)
	}
	want := []ModelTurns{
		{Model: "haiku", Turns: 1, SmallTurns: 1, ByTool: []ToolTurns{
			{Tool: "cline", Turns: 1, NoCallTurns: 1, SmallNoCallTurns: 1},
		}},
		{Model: "opus", Turns: 5, SmallTurns: 4, ByTool: []ToolTurns{
			{Tool: "claude-code", Turns: 4, NoCallTurns: 3, SmallNoCallTurns: 2},
			{Tool: "cline", Turns: 1, NoCallTurns: 1, SmallNoCallTurns: 1},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("TurnSizing = %+v, want %+v", got, want)
	}
}

// The right-sizing scope pools turns however they were run and states each part, so the counts
// keep the start and the sub-agent flag of every turn.
func TestTurnSizingSplitsTurnsByStart(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	at := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	turn := func(key, entrypoint string, sidechain int64) usage.Record {
		return usage.Record{
			Tool: "claude-code", SessionID: "s-" + key, Timestamp: at, Model: "opus", OutputTokens: 50,
			DedupeKey: key, Granularity: "turn", Entrypoint: entrypoint, Sidechain: sidechain,
		}
	}
	if _, err := s.Insert(ctx, []usage.Record{
		turn("a", "cli", 0), turn("b", "cli", 0), turn("c", "cli", 1), turn("d", "sdk-py", 0),
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.TurnSizing(ctx, at.Add(-time.Hour), 300)
	if err != nil {
		t.Fatal(err)
	}
	want := []ModelTurns{{Model: "opus", Turns: 4, SmallTurns: 4, ByTool: []ToolTurns{
		{Tool: "claude-code", Entrypoint: "cli", Turns: 2, NoCallTurns: 2, SmallNoCallTurns: 2},
		{Tool: "claude-code", Entrypoint: "cli", Sidechain: true, Turns: 1, NoCallTurns: 1, SmallNoCallTurns: 1},
		{Tool: "claude-code", Entrypoint: "sdk-py", Turns: 1, NoCallTurns: 1, SmallNoCallTurns: 1},
	}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("TurnSizing = %+v, want %+v", got, want)
	}
}
