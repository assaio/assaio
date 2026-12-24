package ingest

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/config"
	"github.com/assaio/assaio/internal/store"
)

const (
	parentTurn = `{"type":"assistant","uuid":"p1","timestamp":"2026-07-01T10:00:00Z","sessionId":"s1","message":{"id":"msg_p1","model":"claude-x","usage":{"input_tokens":10,"output_tokens":20}}}` + "\n"
	// parentAggregate is the completed sub-agent's last-turn summary in the parent transcript.
	parentAggregate = `{"type":"user","uuid":"p2","timestamp":"2026-07-01T10:02:00Z","sessionId":"s1","toolUseResult":{"agentId":"X","resolvedModel":"claude-x","toolStats":{"linesAdded":7,"linesRemoved":0},"usage":{"input_tokens":5,"output_tokens":1000}}}` + "\n"
	parentLater     = `{"type":"assistant","uuid":"p3","timestamp":"2026-07-01T10:05:00Z","sessionId":"s1","message":{"id":"msg_p3","model":"claude-x","usage":{"input_tokens":1,"output_tokens":3}}}` + "\n"
	agentTurns      = `{"type":"assistant","uuid":"x1","agentId":"X","isSidechain":true,"timestamp":"2026-07-01T10:01:00Z","sessionId":"s1","message":{"id":"msg_x1","model":"claude-x","usage":{"input_tokens":50,"output_tokens":400}}}` + "\n" +
		`{"type":"assistant","uuid":"x2","agentId":"X","isSidechain":true,"timestamp":"2026-07-01T10:01:30Z","sessionId":"s1","message":{"id":"msg_x2","model":"claude-x","usage":{"input_tokens":50,"output_tokens":1000}}}` + "\n"
	// agentPrompt is a readable sub-agent transcript that carries no turn yet.
	agentPrompt = `{"type":"user","uuid":"x0","agentId":"X","isSidechain":true,"timestamp":"2026-07-01T10:00:30Z","sessionId":"s1","message":{"role":"user","content":"go"}}` + "\n"
)

// transcripts is one Claude Code home holding a parent session and, at times, its sub-agent X.
type transcripts struct {
	t             *testing.T
	home          string
	parent, agent string
	st            *store.Store
}

func newTranscripts(t *testing.T) *transcripts {
	t.Helper()
	home := t.TempDir()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	dir := filepath.Join(home, ".claude", "projects", "-home-dev-app")
	return &transcripts{
		t: t, home: home, st: st,
		parent: filepath.Join(dir, "s1.jsonl"),
		agent:  filepath.Join(dir, "s1", "subagents", "agent-X.jsonl"),
	}
}

func (tr *transcripts) run(full bool) {
	tr.t.Helper()
	if _, err := Run(context.Background(), tr.home, tr.st, config.Sources{}, nil, Options{Full: full}); err != nil {
		tr.t.Fatal(err)
	}
}

func (tr *transcripts) remove(path string) {
	tr.t.Helper()
	if err := os.RemoveAll(path); err != nil {
		tr.t.Fatal(err)
	}
}

func (tr *transcripts) want(when string, output int64) {
	tr.t.Helper()
	rows, err := tr.st.Usage(context.Background(), time.Time{})
	if err != nil {
		tr.t.Fatal(err)
	}
	var got int64
	for i := range rows {
		got += rows[i].Out
	}
	if got != output {
		tr.t.Fatalf("%s: output tokens = %d, want %d", when, got, output)
	}
}

// TestAnAggregateStaysUntilItsTurnsAreStored: a sub-agent transcript that exists but holds nothing
// readable replaces nothing, so the parent's aggregate is still the only record of that run.
func TestAnAggregateStaysUntilItsTurnsAreStored(t *testing.T) {
	tests := []struct {
		name  string
		agent func(tr *transcripts)
	}{
		{"an empty transcript", func(tr *transcripts) { write(tr.t, tr.agent, "") }},
		{"a corrupt transcript", func(tr *transcripts) { write(tr.t, tr.agent, "{not json\n") }},
		{"a transcript with no turn yet", func(tr *transcripts) { write(tr.t, tr.agent, agentPrompt) }},
		{"an unreadable transcript", func(tr *transcripts) {
			write(tr.t, tr.agent, "{not json\n")
			if err := os.Chmod(tr.agent, 0); err != nil {
				tr.t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := newTranscripts(t)
			write(t, tr.parent, parentTurn+parentAggregate)
			tr.run(false)
			tr.want("before the sub-agent has a file", 1020)

			tt.agent(tr)
			tr.run(false)
			tr.want("with a file that holds no turn", 1020)
			tr.run(true)
			tr.want("after a full re-read", 1020)

			tr.remove(tr.agent)
			write(t, tr.agent, agentTurns)
			tr.run(false)
			tr.want("once the turns are readable", 1420)
		})
	}
}

// TestARemovedSubagentTranscriptStaysCovered: Claude Code deletes transcripts by age, and a
// sub-agent's goes before a parent that is still being written. The turns it held are stored, so
// re-reading the parent must not put the aggregate beside them.
func TestARemovedSubagentTranscriptStaysCovered(t *testing.T) {
	tests := []struct {
		name   string
		reread func(tr *transcripts)
		want   int64
	}{
		{"the parent is appended to", func(tr *transcripts) {
			write(tr.t, tr.parent, parentTurn+parentAggregate+parentLater)
			tr.run(false)
		}, 1423},
		{"a full re-read", func(tr *transcripts) { tr.run(true) }, 1420},
		{"a resumed session repeats the aggregate", func(tr *transcripts) {
			resumed := filepath.Join(filepath.Dir(tr.parent), "s2.jsonl")
			write(tr.t, resumed, `{"type":"user","uuid":"r2","timestamp":"2026-07-01T11:00:00Z","sessionId":"s2","toolUseResult":{"agentId":"X","resolvedModel":"claude-x","usage":{"input_tokens":5,"output_tokens":1000}}}`+"\n")
			tr.run(false)
		}, 1420},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := newTranscripts(t)
			write(t, tr.parent, parentTurn+parentAggregate)
			write(t, tr.agent, agentTurns)
			tr.run(false)
			tr.want("with both transcripts", 1420)

			tr.remove(tr.agent)
			tt.reread(tr)
			tr.want("after the sub-agent's transcript is gone", tt.want)
		})
	}
}

// TestANestedSubagentsAggregateDoesNotCoverItsParent: a sub-agent's transcript can hold another
// sub-agent's aggregate. That is not a turn of its own.
func TestANestedSubagentsAggregateDoesNotCoverItsParent(t *testing.T) {
	tr := newTranscripts(t)
	write(t, tr.parent, parentTurn+parentAggregate)
	write(t, tr.agent, `{"type":"user","uuid":"n1","agentId":"X","isSidechain":true,"timestamp":"2026-07-01T10:01:00Z","sessionId":"s1","toolUseResult":{"agentId":"Y","resolvedModel":"claude-x","usage":{"input_tokens":5,"output_tokens":600}}}`+"\n")
	tr.run(false)
	tr.want("both aggregates are the only record of their runs", 1620)

	write(t, filepath.Join(filepath.Dir(tr.agent), "agent-Y.jsonl"),
		`{"type":"assistant","uuid":"y1","agentId":"Y","isSidechain":true,"timestamp":"2026-07-01T10:01:10Z","sessionId":"s1","message":{"id":"msg_y1","model":"claude-x","usage":{"input_tokens":5,"output_tokens":700}}}`+"\n")
	tr.run(true)
	tr.want("the nested sub-agent's turns replace its aggregate alone", 1720)
}
