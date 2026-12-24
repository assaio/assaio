// Package prose renders text written for a terminal as HTML, so every page prints the same
// sentence the same way.
package prose

import (
	"html/template"
	"regexp"
	"strings"
)

// asciiDash is how terminal text writes a parenthetical break: a terminal cannot be assumed to
// render U+2014.
const asciiDash = " -- "

// maxFlag is the longest token rendered as a flag. A flag is unbreakable, so a longer token stays
// text the page can wrap.
const maxFlag = 40

var (
	// mark matches a backticked span, or a spaced break outside one. Inside a span " -- " belongs
	// to the command being quoted, so the span matches first.
	mark = regexp.MustCompile("`[^`]+`|" + asciiDash)
	// flag matches a command-line flag in already escaped text, which is why an opening quote is
	// matched by its entity.
	flag = regexp.MustCompile(`(^|[\s(\[{“‘]|&#34;|&#39;)(--[a-z][A-Za-z0-9-]*)`)
)

// HTML renders s for a page: a spaced ASCII dash becomes the em dash it stands for, a backticked
// span a code element, and a bare command-line flag a code element of class "flag", which a page
// must neither re-case nor break. Every part of s is escaped before an element is put around it.
func HTML(s string) template.HTML {
	var b strings.Builder
	last := 0
	for _, m := range mark.FindAllStringIndex(s, -1) {
		b.WriteString(flagged(s[last:m[0]]))
		if found := s[m[0]:m[1]]; found == asciiDash {
			b.WriteString(" — ")
		} else {
			b.WriteString("<code>" + template.HTMLEscapeString(found[1:len(found)-1]) + "</code>")
		}
		last = m[1]
	}
	b.WriteString(flagged(s[last:]))
	return template.HTML(b.String()) //nolint:gosec // G203: every part of s is escaped above; the only markup added is the fixed code element
}

func flagged(s string) string {
	return flag.ReplaceAllStringFunc(template.HTMLEscapeString(s), func(found string) string {
		m := flag.FindStringSubmatch(found)
		if len(m[2]) > maxFlag {
			return found
		}
		return m[1] + `<code class="flag">` + m[2] + `</code>`
	})
}
