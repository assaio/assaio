package trace

import (
	"testing"

	"github.com/assaio/assaio/internal/store"
)

func TestStartClass(t *testing.T) {
	tests := []struct {
		name string
		row  store.SessionRow
		want string
	}{
		{"a terminal run", store.SessionRow{Entrypoint: "cli"}, StartTerminal},
		{"an SDK caller", store.SessionRow{Entrypoint: "sdk-py"}, StartScripted},
		{"a scripted exec run", store.SessionRow{Entrypoint: "exec"}, StartScripted},
		{"a start this build does not know", store.SessionRow{Entrypoint: "vscode"}, StartUnrecognized},
		{"no recorded start", store.SessionRow{}, Startless},
		{"more than one start wins over each of them", store.SessionRow{Entrypoint: "cli", MixedEntrypoints: true}, StartMixed},
		{"more than one start, none kept", store.SessionRow{MixedEntrypoints: true}, StartMixed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StartClass(&tt.row); got != tt.want {
				t.Errorf("StartClass = %q, want %q", got, tt.want)
			}
		})
	}
}
