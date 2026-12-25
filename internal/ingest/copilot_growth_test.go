package ingest

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/config"
)

// TestACopilotSessionMovesItsLinesOnce: the parser credits a session's changed lines to the model
// with the most requests, so a longer session can move all of them to another row.
func TestACopilotSessionMovesItsLinesOnce(t *testing.T) {
	const (
		tokens = `"tokenDetails":{"input":{"tokenCount":100},"output":{"tokenCount":10}}`
		start  = `{"type":"session.start","data":{"sessionId":"s1","context":{"cwd":"/x"}},"timestamp":"2026-07-31T11:37:19Z"}` + "\n"
		first  = `{"type":"session.shutdown","timestamp":"2026-07-31T11:40:00Z","data":{"codeChanges":{"linesAdded":100},"modelMetrics":{"a":{"requests":{"count":5},` + tokens + `}}}}` + "\n"
		second = `{"type":"session.shutdown","timestamp":"2026-07-31T12:40:00Z","data":{"codeChanges":{"linesAdded":150},"modelMetrics":{"a":{"requests":{"count":5},` + tokens + `},"b":{"requests":{"count":10},` + tokens + `}}}}` + "\n"
	)
	root := t.TempDir()
	st := openStore(t)
	for _, body := range []string{start + first, start + first + second} {
		write(t, filepath.Join(root, "session-state", "s1", "events.jsonl"), body)
		if _, err := Run(context.Background(), t.TempDir(), st, config.Sources{Copilot: []string{root}}, nil, Options{}); err != nil {
			t.Fatal(err)
		}
	}
	recs, err := st.Export(context.Background(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]int64{}
	for i := range recs {
		lines[recs[i].Model] = recs[i].LinesAdded
	}
	if len(lines) != 2 || lines["a"] != 0 || lines["b"] != 150 {
		t.Errorf("lines by model = %v, want all 150 on b", lines)
	}
}
