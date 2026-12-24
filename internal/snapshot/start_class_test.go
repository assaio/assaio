package snapshot_test

import (
	"bytes"
	"strconv"
	"testing"

	"github.com/assaio/assaio/internal/usage"
)

func TestASessionLineCarriesItsStartClassAndNotTheRawStart(t *testing.T) {
	st := fixtureStore(t)
	tests := []struct {
		session string
		starts  []string
		want    string
	}{
		{"s-cli", []string{"cli"}, "terminal"},
		{"s-py", []string{"sdk-py"}, "scripted"},
		{"s-exec", []string{"exec"}, "scripted"},
		{"s-desktop", []string{"some-desktop-app"}, "unrecognized"},
		{"s-both", []string{"cli", "sdk-cli"}, "mixed"},
		{"s-partly-recorded", []string{"cli", ""}, "terminal"},
		{"s-silent", []string{""}, "startless"},
	}
	for _, tt := range tests {
		var turns []usage.Record
		for i, start := range tt.starts {
			turn := claudeTurn(tt.session, tt.session+strconv.Itoa(i), keyFirst, i)
			turn.Entrypoint = start
			turns = append(turns, turn)
		}
		reread(t, st, turns...)
	}
	doc := export(t, st, false)
	lines := rawLines(t, doc)
	for _, tt := range tests {
		t.Run(tt.session, func(t *testing.T) {
			if got := find(t, lines, "session", tt.session)["startClass"]; got != tt.want {
				t.Errorf("startClass = %v, want %s", got, tt.want)
			}
		})
	}
	for line := range bytes.Lines(doc) {
		if bytes.Contains(line, []byte(`"type":"session"`)) && bytes.Contains(line, []byte("some-desktop-app")) {
			t.Errorf("a session line carries the raw start: %s", line)
		}
	}
}
