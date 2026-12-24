package attribution

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTheSummaryStatesWhoseSessionsCoverageIsOver(t *testing.T) {
	var results []Result
	for class, n := range map[string]int{
		"terminal": 5, "scripted": 4, "unrecognized": 2, "mixed": 1, "startless": 2, "": 1, "a class added later": 1,
	} {
		for range n {
			results = append(results, Result{Status: statusUnmatched, Session: Session{Start: class}})
		}
	}
	results[0].Status = statusMatched
	got := Summarize(results)
	want := StartClasses{Terminal: 5, Scripted: 4, Unrecognized: 3, Mixed: 1, Startless: 3}
	if got.StartClasses != want {
		t.Fatalf("start classes = %+v, want %+v", got.StartClasses, want)
	}
	if got.Population != 16 || *got.CandidateCoverage != 1.0/16 {
		t.Errorf("coverage narrowed to part of the population: %+v", got)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	const shape = `"startClasses":{"terminal":5,"scripted":4,"unrecognized":3,"mixed":1,"startless":3}`
	if !strings.Contains(string(data), shape) {
		t.Errorf("JSON = %s, want %s", data, shape)
	}
	var out strings.Builder
	if err := RenderText(&out, &Document{Summary: got}); err != nil {
		t.Fatal(err)
	}
	const line = "session starts: 5 terminal · 4 scripted or SDK · 3 unrecognized · 1 mixed (multiple starts) · 3 with no start this build could read. Coverage includes all five groups."
	if !strings.Contains(out.String(), line) {
		t.Errorf("text missing %q:\n%s", line, out.String())
	}
}
