package attribution

import (
	"fmt"
	"io"
)

// StartClasses counts a population's sessions by how each was started. A script commits as a person
// does, so none is left out of coverage; the split says whose sessions the coverage is over.
type StartClasses struct {
	Terminal     int `json:"terminal"`
	Scripted     int `json:"scripted"`
	Unrecognized int `json:"unrecognized"`
	Mixed        int `json:"mixed"`
	Startless    int `json:"startless"`
}

// add counts one session. A class this package does not know is counted as unrecognized, so the
// classes always sum to the population.
func (s *StartClasses) add(class string) {
	switch class {
	case "terminal":
		s.Terminal++
	case "scripted":
		s.Scripted++
	case "mixed":
		s.Mixed++
	case "", "startless":
		s.Startless++
	default:
		s.Unrecognized++
	}
}

func renderStartClasses(w io.Writer, s *StartClasses) error {
	_, err := fmt.Fprintf(w,
		"  session starts: %d terminal · %d scripted or SDK · %d unrecognized · %d mixed (multiple starts) · %d with no start this build could read. Coverage includes all five groups.\n",
		s.Terminal, s.Scripted, s.Unrecognized, s.Mixed, s.Startless)
	return err
}
