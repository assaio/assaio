package attribution

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/assaio/assaio/internal/layer"
)

func TestSummarizeUsesOneExplicitPopulation(t *testing.T) {
	results := []Result{
		{Status: statusMatched},
		{Status: statusAmbiguous},
		{Status: statusUnmatched},
		{Status: statusUnmatched},
	}
	got := Summarize(results)
	if got.Population != 4 || got.Matched != 1 || got.Ambiguous != 1 || got.Unmatched != 2 {
		t.Fatalf("counts = %#v", got)
	}
	if got.CandidateCovered != 2 || *got.CandidateCoverage != 0.5 || *got.ResolvedCoverage != 0.25 {
		t.Fatalf("coverage = %#v", got)
	}
	if got.Layer != layer.Output {
		t.Fatalf("layer = %q, want output: a candidate is a commit near a session, not a result that held", got.Layer)
	}
}

func TestSummarizeStatesNoShareOverAnEmptyPopulation(t *testing.T) {
	got := Summarize(nil)
	if got.CandidateCoverage != nil || got.ResolvedCoverage != nil {
		t.Fatalf("coverage over no session = %v / %v, want none", got.CandidateCoverage, got.ResolvedCoverage)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"candidateCoverage":null`, `"resolvedCoverage":null`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("JSON = %s, want %s", data, want)
		}
	}
	var out strings.Builder
	if err := RenderText(&out, &Document{Summary: got}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "candidate coverage: — (0/0) · resolved coverage: — (0/0)") {
		t.Errorf("text over no session prints a share:\n%s", out.String())
	}
}
