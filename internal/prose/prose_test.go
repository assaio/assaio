package prose

import (
	"html/template"
	"testing"
)

func TestHTML(t *testing.T) {
	const (
		noAnonymize = `<code class="flag">--no-anonymize</code>`
		longest     = "--aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	)
	if len(longest) != maxFlag {
		t.Fatalf("the longest flag of this table is %d characters, maxFlag is %d", len(longest), maxFlag)
	}
	tests := []struct {
		name string
		in   string
		want template.HTML
	}{
		{"spaced break becomes an em dash", "a spike nobody noticed -- a runaway loop", "a spike nobody noticed — a runaway loop"},
		{"every occurrence, not just the first", "one -- two -- three", "one — two — three"},
		{"an unspaced range is untouched", "2024--2025", "2024--2025"},
		{"text without a break is unchanged", "Usage is broad across projects.", "Usage is broad across projects."},
		{"empty stays empty", "", ""},
		{"a backticked span becomes code", "run `assaio-agent backfill` first", "run <code>assaio-agent backfill</code> first"},
		{"every span, with a break between two", "`backfill` -- then `sync`", "<code>backfill</code> — then <code>sync</code>"},
		{"a separator inside a command is the command's", "`git log -- docs`", "<code>git log -- docs</code>"},
		{"an unpaired backtick is left alone", "a stray ` here -- and on", "a stray ` here — and on"},
		{"the odd backtick after a pair is left alone", "`sync` and ` alone", "<code>sync</code> and ` alone"},
		{"an empty pair quotes nothing", "``", "``"},

		{"a flag mid-sentence", "run with --no-anonymize for real names", "run with " + noAnonymize + " for real names"},
		{"a flag at the start", "--no-anonymize reveals", noAnonymize + " reveals"},
		{"a flag before a full stop", "use --no-anonymize.", "use " + noAnonymize + "."},
		{"a flag right after a break", "never ranked -- --no-anonymize reveals", "never ranked — " + noAnonymize + " reveals"},
		{"a flag in brackets and quotes", "(--no-anonymize) \"--no-anonymize\" '--no-anonymize'", "(" + noAnonymize + ") &#34;" + noAnonymize + "&#34; &#39;" + noAnonymize + "&#39;"},
		{"two flags in a row", "--by --since=30d", `<code class="flag">--by</code> <code class="flag">--since</code>=30d`},
		{"a flag inside a span is not wrapped twice", "run `assaio-agent report --anonymize` first", "run <code>assaio-agent report --anonymize</code> first"},
		{"a word joined by two hyphens is no flag", "well--known", "well--known"},
		{"an upper-case or numeric token is no flag", "--X and --2", "--X and --2"},
		{"three hyphens are no flag", "a ---rule", "a ---rule"},
		{"a flag before a comma", "--by, then", `<code class="flag">--by</code>, then`},
		{"a flag after a square bracket", "[--by]", `[<code class="flag">--by</code>]`},
		{"a token at the longest a flag may be", longest, `<code class="flag">` + longest + `</code>`},
		{"a longer token stays text the page can wrap", longest + "a", longest + "a"},

		{"markup outside a span stays escaped", "a <b> & \"c\"", "a &lt;b&gt; &amp; &#34;c&#34;"},
		{"markup inside a span stays escaped", "a <b> and `<script>` here", "a &lt;b&gt; and <code>&lt;script&gt;</code> here"},
		{"a tag split by a span stays escaped", "<img `src=x` onerror=y>", "&lt;img <code>src=x</code> onerror=y&gt;"},
		{"markup glued to a flag stays escaped", "--a<script>", `<code class="flag">--a</code>&lt;script&gt;`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := HTML(tt.in); got != tt.want {
				t.Fatalf("HTML(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
