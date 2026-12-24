package dashboard

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/analyze"
	"github.com/assaio/assaio/internal/store"
)

var tagPattern = regexp.MustCompile(`<[^>]*>`)

// visibleText is the page body without its markup or script: what a reader sees.
func visibleText(t *testing.T, page string) string {
	t.Helper()
	_, body, ok := strings.Cut(page, "<body>")
	if !ok {
		t.Fatal("page has no body")
	}
	body, _, ok = strings.Cut(body, "<script>")
	if !ok {
		t.Fatal("page has no script to end the visible body at")
	}
	return tagPattern.ReplaceAllString(body, "")
}

// TestThePagePrintsNoTerminalSpelling renders every section the page has, so a template edit that
// prints validator or catalog text without prose fails here.
func TestThePagePrintsNoTerminalSpelling(t *testing.T) {
	unpriced := []store.UsageRow{
		{Day: "2026-07-10", Tool: "claude-code", Model: "claude-opus-4-5", Project: "web", In: 10, Out: 20},
		{Day: "2026-07-11", Tool: "gemini-cli", Model: "no-such-model", Project: "web", In: 10, Out: 20},
	}
	input := func(rows []store.UsageRow) analyze.Input {
		return analyze.BuildInput(rows, nil, fixturePrices(), fixtureNow, 7*24*time.Hour, analyze.Delegation{})
	}
	for name, in := range map[string]analyze.Input{
		"demo":     fixtureInput(),
		"empty":    input(nil),
		"unpriced": input(unpriced),
		"team":     fixtureInputWithMembers(),
	} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := RenderHTML(&buf, Build(in, "last 30 days", true, fixtureSubpaths(), nil)); err != nil {
				t.Fatal(err)
			}
			text := visibleText(t, buf.String())
			for _, spelling := range []string{" -- ", "`"} {
				if i := strings.Index(text, spelling); i >= 0 {
					t.Errorf("page prints %q: ...%s...", spelling, text[max(0, i-60):min(len(text), i+60)])
				}
			}
			_, footer, _ := strings.Cut(buf.String(), `<footer class="colophon">`)
			if !strings.Contains(footer, `<code class="flag">--no-anonymize</code>`) {
				t.Error("footer does not mark --no-anonymize as a flag")
			}
			if !strings.Contains(buf.String(), "<code>assaio-agent signals coverage</code>") {
				t.Error("page does not mark a quoted command as code")
			}
		})
	}
}
