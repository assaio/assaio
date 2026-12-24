package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
)

func sizedInput(turns ...store.ModelTurns) Input {
	in := BuildInput(nil, nil, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
	in.TurnSizing = turns
	return in
}

// TestModelRightSizingNamesSmallPremiumTurns checks that a model whose premium turns are
// mostly tiny-output has that share reported -- and reported without a verdict: a short answer
// can still need the strong model. It reads the per-turn TurnSizing counts (the daily Usage
// aggregate can't answer this), so the cheaper model's turns must be ignored.
func TestModelRightSizingNamesSmallPremiumTurns(t *testing.T) {
	got := mustGet(t, rightSizeName).Analyze(sizedInput(
		store.ModelTurns{Model: "claude-opus-4-5", Turns: 25, SmallTurns: 20, ByTool: []store.ToolTurns{
			{Tool: "claude-code", Turns: 25, NoCallTurns: 25, SmallNoCallTurns: 20},
		}},
		store.ModelTurns{Model: "claude-sonnet-4-5", Turns: 100, SmallTurns: 90, ByTool: []store.ToolTurns{
			{Tool: "claude-code", Turns: 100, NoCallTurns: 100, SmallNoCallTurns: 90},
		}},
	))
	if got.Read != reportedRead {
		t.Fatalf("Read = %+v, want the share reported rather than graded", got.Read)
	}
	if !strings.Contains(figureValues(got.Figures), "80%") {
		t.Fatalf("Figures = %q, want 80%% small-output premium", figureValues(got.Figures))
	}
	if !strings.Contains(got.Takeaway, "-- 20 to review for a cheaper or faster model") {
		t.Fatalf("Takeaway = %q, want the candidate turns named", got.Takeaway)
	}
}

// A turn that only issued a tool call writes few tokens whatever the size of the work behind the
// call, so it is neither a candidate nor in the denominator; a source that records no call
// cannot say which of its turns those are.
func TestModelRightSizingJudgesOnlyTurnsThatCalledNoTool(t *testing.T) {
	for _, tc := range []struct {
		name              string
		byTool            []store.ToolTurns
		share, candidates string
		read              Read
		scope             []string
		takeaway          string
	}{
		{
			name:   "tool-call turns are left out of both sides",
			byTool: []store.ToolTurns{{Tool: "claude-code", Turns: 100, NoCallTurns: 40, SmallNoCallTurns: 10}},
			share:  "25%", candidates: "10", read: reportedRead,
			scope:    []string{"40 of 100", "60 (60%) called a tool"},
			takeaway: "called no tool",
		},
		{
			name: "a source recording no calls is withheld beside one that does",
			byTool: []store.ToolTurns{
				{Tool: "claude-code", Turns: 50, NoCallTurns: 40, SmallNoCallTurns: 10},
				{Tool: "cline", Turns: 50, NoCallTurns: 50, SmallNoCallTurns: 50},
			},
			share: "25%", candidates: "10", read: reportedRead,
			scope:    []string{"40 of 100", "10 (10%) called a tool", "50 (50%) came from a source that records no tool calls"},
			takeaway: "called no tool",
		},
		{
			name:   "nothing here records a call",
			byTool: []store.ToolTurns{{Tool: "cline", Turns: 100, NoCallTurns: 100, SmallNoCallTurns: 90}},
			share:  "—", candidates: "—", read: noDataRead,
			scope:    []string{"0 of 100", "100 (100%) came from a source"},
			takeaway: "No source behind these premium-model turns records tool calls",
		},
		{
			name:   "every turn called a tool",
			byTool: []store.ToolTurns{{Tool: "claude-code", Turns: 100}},
			share:  "—", candidates: "0", read: noDataRead,
			scope:    []string{"0 of 100", "100 (100%) called a tool"},
			takeaway: "Too few premium-model turns without a tool call",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := mustGet(t, rightSizeName).Analyze(sizedInput(store.ModelTurns{Model: "claude-opus-4-5", Turns: 100, SmallTurns: 90, ByTool: tc.byTool}))
			if f := findFigure(t, got.Figures, "small-output premium"); f.Value != tc.share {
				t.Errorf("small-output premium = %q, want %q", f.Value, tc.share)
			}
			if f := findFigure(t, got.Figures, "downgrade candidates"); f.Value != tc.candidates {
				t.Errorf("downgrade candidates = %q, want %q", f.Value, tc.candidates)
			}
			if f := findFigure(t, got.Figures, "downgrade candidates"); f.Value == "—" && f.Note != "no source behind these premium turns records tool calls" {
				t.Errorf("downgrade candidates note = %q, want the premium turns' own sources blamed", f.Note)
			}
			if got.Read != tc.read {
				t.Errorf("Read = %+v, want %+v", got.Read, tc.read)
			}
			if !strings.Contains(got.Takeaway, tc.takeaway) {
				t.Errorf("Takeaway = %q, want %q", got.Takeaway, tc.takeaway)
			}
			for _, want := range tc.scope {
				if !strings.Contains(got.Caveats[0], want) {
					t.Errorf("scope = %q, want %q", got.Caveats[0], want)
				}
			}
		})
	}
}

// Terminal, sub-agent and scripted turns are one population here on purpose, so the scope has to
// say so and how large each part is.
func TestModelRightSizingStatesHowItsTurnsWereRun(t *testing.T) {
	got := mustGet(t, rightSizeName).Analyze(sizedInput(store.ModelTurns{Model: "claude-opus-4-5", Turns: 100, ByTool: []store.ToolTurns{
		{Tool: "claude-code", Entrypoint: "cli", Turns: 50, NoCallTurns: 30, SmallNoCallTurns: 10},
		{Tool: "claude-code", Entrypoint: "cli", Sidechain: true, Turns: 20, NoCallTurns: 12, SmallNoCallTurns: 6},
		{Tool: "claude-code", Entrypoint: "sdk-py", Turns: 20, NoCallTurns: 7, SmallNoCallTurns: 7},
		{Tool: "claude-code", Entrypoint: "", Turns: 5, NoCallTurns: 2},
		{Tool: "claude-code", Entrypoint: "vscode", Turns: 5, NoCallTurns: 1},
	}}))
	const want = "counted together however they were run: 30 in terminal sessions, 12 inside sub-agents, 7 from a script or an SDK caller, 3 with a start"
	if !strings.Contains(got.Caveats[0], "52 of 100") || !strings.Contains(got.Caveats[0], want) {
		t.Errorf("scope = %q, want %q", got.Caveats[0], want)
	}
	if f := findFigure(t, got.Figures, "downgrade candidates"); f.Value != "23" {
		t.Errorf("downgrade candidates = %q, want every start pooled", f.Value)
	}
}
