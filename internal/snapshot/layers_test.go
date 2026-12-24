package snapshot_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/assaio/assaio/internal/layer"
	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/signal"
)

// positions are the numbers that order or name a record and measure nothing.
var positions = []string{"step.timeline", "step.seq", "step.target"}

// TestEveryFigureStatesItsLayer holds the manifest to the numbers its layers claim to cover -- the
// counts and every record line -- so a figure added there later cannot leave without one, and no
// layer is stated for a part of the manifest the claim leaves out.
func TestEveryFigureStatesItsLayer(t *testing.T) {
	lines := rawLines(t, export(t, fixtureStore(t), true))
	layers, _ := lines[0]["layers"].(map[string]any)
	for path, l := range layers {
		if name, _ := l.(string); !layer.Valid(layer.Layer(name)) {
			t.Errorf("%s states layer %v", path, l)
		}
		kind, field, _ := strings.Cut(path, ".")
		if !slices.Contains(strings.Fields(allowed[kind]), field) {
			t.Errorf("layers names %q, which no line carries", path)
		}
		if kind == "manifest" && !strings.HasPrefix(field, "counts.") {
			t.Errorf("layers names %q, outside the counts it covers", path)
		}
	}
	kinds := map[string]bool{}
	for _, line := range lines {
		kind, _ := line["type"].(string)
		kinds[kind] = true
		figures := any(line)
		prefix := kind + "."
		if kind == "manifest" {
			figures, prefix = line["counts"], "manifest.counts."
		}
		fieldPaths(prefix, figures, func(path string) {
			full := map[string]any{kind: line}
			if _, isNumber := lookup(full, path).(float64); !isNumber || slices.Contains(positions, path) {
				return
			}
			if layers[path] == nil {
				t.Errorf("%s is a number with no layer", path)
			}
		})
	}
	for _, kind := range []string{"manifest", "usage", "session", "step"} {
		if !kinds[kind] {
			t.Errorf("the document holds no %s line, so its figures were not checked", kind)
		}
	}
}

// TestALayerIsTheOneItsSignalDeclares: a figure cannot sit on one layer in `signals` and on another
// in the export.
func TestALayerIsTheOneItsSignalDeclares(t *testing.T) {
	var manifest struct {
		Layers map[string]layer.Layer `json:"layers"`
	}
	doc := export(t, fixtureStore(t), false)
	if err := json.NewDecoder(strings.NewReader(string(doc))).Decode(&manifest); err != nil {
		t.Fatal(err)
	}
	declared := map[string]layer.Layer{}
	catalog := signal.Catalog()
	for i := range catalog {
		declared[catalog[i].ID] = catalog[i].Layer
	}
	for path, id := range map[string]string{
		"usage.tokens.input": parser.SignalTokensInput, "usage.tokens.reasoning": parser.SignalTokensReasoning,
		"usage.cost.usd": parser.SignalCostEstimated, "usage.activity.linesAdded": parser.SignalLinesAdded,
		"usage.activity.linesRemoved": parser.SignalLinesRemoved, "usage.activity.reworkLines": parser.SignalReworkLines,
		"usage.activity.edits": parser.SignalEditsCount, "usage.activity.toolCalls": parser.SignalToolCallsCount,
		"usage.activity.toolErrors": parser.SignalToolErrorsCount, "usage.activity.rejected": parser.SignalRejectedCount,
		"usage.activity.compactions": parser.SignalCompactionsCount, "session.turns": parser.SignalTurnsCount,
		"session.activeMinutes": parser.SignalActiveMinutes, "manifest.counts.sessions": parser.SignalSessionsCount,
		"step.outcome": parser.SignalStepOutcome,
	} {
		if got := manifest.Layers[path]; got == "" || got != declared[id] {
			t.Errorf("%s = %q, but %s declares %q", path, got, id, declared[id])
		}
	}
}
