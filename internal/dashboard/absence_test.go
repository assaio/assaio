package dashboard

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/analyze"
	"github.com/assaio/assaio/internal/store"
)

// TestThePageWithholdsWhatNoSourceMeasured: a team whose tools record no changed line has not
// written zero lines, and usage that names no working directory is not usage in zero projects.
func TestThePageWithholdsWhatNoSourceMeasured(t *testing.T) {
	const drillLines = `stat__value tnum">`
	tests := []struct {
		name     string
		rows     []store.UsageRow
		subpaths []store.SubpathRow
		want     []string
	}{
		{
			"no lines, no working directory",
			[]store.UsageRow{{Tool: "gemini-cli", Model: "m", Member: "alice", In: 10}},
			nil,
			[]string{"— projects", "<strong>— AI lines</strong>"},
		},
		{
			"a measured zero",
			[]store.UsageRow{{Tool: "claude-code", Model: "m", Member: "alice", Project: "web", In: 10}},
			[]store.SubpathRow{{Subpath: "", Sessions: 1, Tools: []string{"claude-code"}}},
			[]string{"1 projects", "<strong>0 AI lines</strong>", drillLines + "0<", `(root)</td><td class="tnum">0<`},
		},
		{
			"a named project whose source records no lines",
			[]store.UsageRow{{Tool: "gemini-cli", Model: "m", Member: "alice", Project: "web", In: 10}},
			[]store.SubpathRow{{Subpath: "", Sessions: 1, Tools: []string{"gemini-cli"}}},
			[]string{"1 projects", "<strong>— AI lines</strong>", drillLines + "—<", `(root)</td><td class="tnum">—<`},
		},
		{
			"a project where only one of two sources records lines",
			[]store.UsageRow{
				{Tool: "claude-code", Model: "m", Member: "alice", Project: "web", In: 10, LinesAdded: 5},
				{Tool: "gemini-cli", Model: "m", Member: "alice", Project: "web", In: 10},
			},
			[]store.SubpathRow{
				{Subpath: "app", Lines: 5, Sessions: 2, Tools: []string{"claude-code", "gemini-cli"}},
				{Subpath: "docs", Sessions: 1, Tools: []string{"gemini-cli"}},
				{Subpath: "lib", Sessions: 1, Tools: []string{"claude-code"}},
				{Subpath: "web", Sessions: 2, Tools: []string{"claude-code", "gemini-cli"}},
			},
			[]string{
				drillLines + "5<", `app</td><td class="tnum">5<`, `docs</td><td class="tnum">—<`,
				`lib</td><td class="tnum">0<`, `web</td><td class="tnum">—<`,
			},
		},
		{"no usage", nil, nil, []string{"0 projects"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := analyze.BuildInput(tt.rows, nil, fixturePrices(), fixtureNow, 7*24*time.Hour, analyze.Delegation{})
			var buf bytes.Buffer
			if err := RenderHTML(&buf, Build(in, "last 30 days", false, tt.subpaths, nil)); err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.want {
				if !strings.Contains(buf.String(), want) {
					t.Errorf("page lacks %q", want)
				}
			}
		})
	}
}

// TestTheSubpathTableExplainsItsDash: the total can be a number over a column holding dashes, so the
// table says what one means -- and says nothing when it prints none.
func TestTheSubpathTableExplainsItsDash(t *testing.T) {
	rows := []store.UsageRow{
		{Tool: "claude-code", Model: "m", Project: "web", In: 10, LinesAdded: 5},
		{Tool: "gemini-cli", Model: "m", Project: "web", In: 10},
	}
	app := store.SubpathRow{Subpath: "app", Lines: 5, Sessions: 1, Tools: []string{"claude-code"}}
	for name, tc := range map[string]struct {
		subpaths []store.SubpathRow
		want     bool
	}{
		"a withheld count":  {[]store.SubpathRow{app, {Subpath: "docs", Sessions: 1, Tools: []string{"gemini-cli"}}}, true},
		"every one counted": {[]store.SubpathRow{app, {Subpath: "lib", Sessions: 1, Tools: []string{"claude-code"}}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			in := analyze.BuildInput(rows, nil, fixturePrices(), fixtureNow, 7*24*time.Hour, analyze.Delegation{})
			var buf bytes.Buffer
			if err := RenderHTML(&buf, Build(in, "last 30 days", false, tc.subpaths, nil)); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(buf.String(), "means no line count can be stated there"); got != tc.want {
				t.Errorf("explained = %v, want %v", got, tc.want)
			}
			for _, label := range []string{" sessions, scripted runs included ·", ">sessions recorded in this project alone, scripted runs included<"} {
				if !strings.Contains(buf.String(), label) {
					t.Errorf("no session count states its population as %q", label)
				}
			}
		})
	}
}
