package share

import (
	"bytes"
	"strings"
	"testing"
)

// TestTheFinePrintIsProseOnlyOnThePage: the list under the card is HTML, while the terminal card
// prints the same lines as text, where a backtick and an ASCII dash are what a reader expects.
func TestTheFinePrintIsProseOnlyOnThePage(t *testing.T) {
	in := sampleInput(t)
	a := Build(in, evaluated(&in), "last 30 days", Basis{Sample: true})
	var page bytes.Buffer
	if err := RenderHTML(&page, &a); err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(page.String(), `<ul class="fine">`)
	list, _, ok := strings.Cut(list, "</ul>")
	if !ok || strings.Count(list, "<li>") != len(a.Fine) {
		t.Fatalf("page does not list the %d lines of fine print", len(a.Fine))
	}
	for _, spelling := range []string{" -- ", "`"} {
		if strings.Contains(list, spelling) {
			t.Errorf("fine print on the page prints %q: %s", spelling, list)
		}
		if !strings.Contains(strings.Join(a.Fine, "\n"), spelling) || !strings.Contains(Text(&a), spelling) {
			t.Errorf("the terminal card no longer carries %q", spelling)
		}
	}
	for _, want := range []string{"<code>assaio-agent demo</code>", "sessions recorded as run from a terminal — all "} {
		if !strings.Contains(list, want) {
			t.Errorf("fine print lacks %q", want)
		}
	}
}
