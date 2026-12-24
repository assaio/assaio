package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/assaio/assaio/internal/store"
)

// TestInventoryLineWithholdsAnUnnamedCount: usage that names no project came from a source with
// no working directory, which is not usage in zero projects. An empty window really holds none.
func TestInventoryLineWithholdsAnUnnamedCount(t *testing.T) {
	tests := []struct {
		name string
		rows []store.UsageRow
		want string
	}{
		{"no source names a project", []store.UsageRow{{Tool: "gemini-cli", Model: "m", In: 1}}, "— projects · 1 models · 1 tools"},
		{"no source names a project or a model", []store.UsageRow{{Tool: "agy"}}, "— projects · — models · 1 tools"},
		{"one source of two names one", []store.UsageRow{{Tool: "agy"}, {Tool: "codex", Model: "m", Project: "p"}}, "1 projects · 1 models · 2 tools"},
		{"no usage", nil, "0 projects · 0 models · 0 tools"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := Insights{Inventory: BuildInventory(tt.rows, table())}
			var buf bytes.Buffer
			if err := RenderStatusSummary(&buf, &in); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(buf.String(), tt.want) {
				t.Fatalf("inventory line = %q, want it to open %q", strings.SplitN(buf.String(), "\n", 2)[0], tt.want)
			}
		})
	}
}
