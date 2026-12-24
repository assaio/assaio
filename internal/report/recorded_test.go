package report

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/assaio/assaio/internal/store"
)

// TestAnUnkeptCounterIsAbsentInEveryFormat: a source that keeps no cache-write or reasoning
// counter wrote no figure, so the table prints a dash, JSON null and CSV an empty cell, and a
// group is absent only when none of its sources keeps the counter.
func TestAnUnkeptCounterIsAbsentInEveryFormat(t *testing.T) {
	row := func(tool string, cacheWrite, reasoning int64) store.UsageRow {
		return store.UsageRow{
			Day: "2026-07-01", Tool: tool, Model: "claude-opus-4-5", Project: "p",
			In: 10, Out: 20, CacheRead: 30, CacheWrite: cacheWrite, Reasoning: reasoning,
		}
	}
	tests := []struct {
		name string
		rows []store.UsageRow
		// "" is an absent counter; anything else is the figure every format prints.
		cacheWrite, reasoning string
	}{
		{"claude-code keeps no reasoning count", []store.UsageRow{row("claude-code", 0, 0)}, "0", ""},
		{"cline keeps no reasoning count", []store.UsageRow{row("cline", 7, 0)}, "7", ""},
		{"codex keeps no cache-write count", []store.UsageRow{row("codex", 0, 5)}, "", "5"},
		{"gemini-cli keeps no cache-write count", []store.UsageRow{row("gemini-cli", 0, 0)}, "", "0"},
		{"copilot-cli keeps both", []store.UsageRow{row("copilot-cli", 0, 0)}, "0", "0"},
		{"a group of codex and gemini-cli", []store.UsageRow{row("codex", 0, 5), row("gemini-cli", 0, 2)}, "", "7"},
		{"a group of claude-code and codex", []store.UsageRow{row("claude-code", 7, 0), row("codex", 0, 5)}, "7", "5"},
		{"a plugin that stated a cache write", []store.UsageRow{row("plugin:x", 7, 0)}, "7", "0"},
		{"a plugin that stated none", []store.UsageRow{row("plugin:x", 0, 0)}, "", "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := Aggregate(Build(tt.rows, table()), "project")
			if err != nil {
				t.Fatal(err)
			}
			var tbl bytes.Buffer
			if err := RenderTable(&tbl, rows, "project"); err != nil {
				t.Fatal(err)
			}
			if got, want := tableCells(t, tbl.String(), "p")[4], or(tt.cacheWrite, "—"); got != want {
				t.Errorf("table Cache W = %q, want %q", got, want)
			}

			decoded, csv := jsonFields(t, rows), csvRecords(t, rows)
			for column, want := range map[string]string{"cache_write": tt.cacheWrite, "reasoning": tt.reasoning} {
				if got := string(decoded[0][column]); got != or(want, "null") {
					t.Errorf("json %s = %s, want %s", column, got, or(want, "null"))
				}
				if got := csv[1][indexOf(csv[0], column)]; got != want {
					t.Errorf("csv %s = %q, want %q", column, got, want)
				}
			}
		})
	}
}

// TestASourceWithNoTokenCounterStatesNoTokenFigure: its token cells are absent in every format,
// alone and beside a source that counts, where the group's figure is the counted usage's.
func TestASourceWithNoTokenCounterStatesNoTokenFigure(t *testing.T) {
	agy := store.UsageRow{Tool: "agy", Project: "p", Edits: 3}
	counted := store.UsageRow{Tool: "claude-code", Model: "claude-opus-4-5", Project: "p", In: 10, Out: 20}
	columns := []string{"in", "out", "cache_read"}
	tests := []struct {
		name string
		rows []store.UsageRow
		want []string
	}{
		{"no counter", []store.UsageRow{agy}, []string{"", "", ""}},
		{"beside a source that counts", []store.UsageRow{agy, counted}, []string{"10", "20", "0"}},
		{"a measured zero", []store.UsageRow{{Tool: "claude-code", Project: "p"}}, []string{"0", "0", "0"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := Aggregate(Build(tt.rows, table()), "project")
			if err != nil {
				t.Fatal(err)
			}
			var tbl bytes.Buffer
			if err := RenderTable(&tbl, rows, "project"); err != nil {
				t.Fatal(err)
			}
			cells, decoded, csv := tableCells(t, tbl.String(), "p"), jsonFields(t, rows)[0], csvRecords(t, rows)
			for i, column := range columns {
				if got, want := cells[i+1], or(tt.want[i], "—"); got != want {
					t.Errorf("table %s = %q, want %q", column, got, want)
				}
				if got, want := string(decoded[column]), or(tt.want[i], "null"); got != want {
					t.Errorf("json %s = %s, want %s", column, got, want)
				}
				if got := csv[1][indexOf(csv[0], column)]; got != tt.want[i] {
					t.Errorf("csv %s = %q, want %q", column, got, tt.want[i])
				}
			}
		})
	}
}

// TestAGroupStatesTheOutputItsReasoningCovers: beside a source that never counts reasoning apart,
// a group's reasoning over its whole output would understate the share.
func TestAGroupStatesTheOutputItsReasoningCovers(t *testing.T) {
	claude := store.UsageRow{Tool: "claude-code", Project: "p", Out: 100}
	codex := store.UsageRow{Tool: "codex", Project: "p", Out: 40, Reasoning: 10}
	tests := []struct {
		name               string
		rows               []store.UsageRow
		reasoning, covered string
	}{
		{"no source counts it", []store.UsageRow{claude}, "null", "0"},
		{"one of two does", []store.UsageRow{claude, codex}, "10", "40"},
		{"every source does", []store.UsageRow{codex, codex}, "20", "80"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := Aggregate(Build(tt.rows, table()), "project")
			if err != nil {
				t.Fatal(err)
			}
			got, csv := jsonFields(t, rows)[0], csvRecords(t, rows)
			if string(got["reasoning"]) != tt.reasoning || string(got["out_reasoning_counted"]) != tt.covered {
				t.Errorf("json reasoning %s of %s, want %s of %s", got["reasoning"], got["out_reasoning_counted"], tt.reasoning, tt.covered)
			}
			if cell := csv[1][indexOf(csv[0], "out_reasoning_counted")]; cell != tt.covered {
				t.Errorf("csv out_reasoning_counted = %q, want %q", cell, tt.covered)
			}
		})
	}
}

func jsonFields(t *testing.T, rows []Row) []map[string]json.RawMessage {
	t.Helper()
	var buf bytes.Buffer
	if err := RenderJSON(&buf, rows); err != nil {
		t.Fatal(err)
	}
	var decoded []map[string]json.RawMessage
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

// TestGroupingLeavesItsRowsAlone: a group's counter starts from its first row's, and must not be
// that row's own storage.
func TestGroupingLeavesItsRowsAlone(t *testing.T) {
	built := Build([]store.UsageRow{
		{Tool: "claude-code", Model: "m", CacheWrite: 7},
		{Tool: "claude-code", Model: "m", CacheWrite: 5},
	}, table())
	for range 2 {
		rows, err := Aggregate(built, "tool")
		if err != nil {
			t.Fatal(err)
		}
		if got := rows[0].CacheWriteRecorded; got == nil || *got != 12 {
			t.Fatalf("grouped cache write = %v, want 12", got)
		}
	}
}

func or(s, absent string) string {
	if s == "" {
		return absent
	}
	return s
}
