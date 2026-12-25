package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShareWritesWhereOutputSays(t *testing.T) {
	tests := []struct {
		name string
		args []string
		// file is what the run must leave behind, "" for none.
		file, opens string
		printsText  bool
	}{
		{"text to the terminal", []string{"--format", "text"}, "", "", true},
		{"text to a file", []string{"--format", "text", "--output", "card.txt"}, "card.txt", "", false},
		{"html to its default file", nil, shareDefaultOutput, "<!doctype html>", false},
		{"html to a named file", []string{"--output", "card.html"}, "card.html", "<!doctype html>", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
			var stdout bytes.Buffer
			root := NewRootCmd()
			root.SetOut(&stdout)
			root.SetErr(&bytes.Buffer{})
			root.SetArgs(append([]string{"share", "--demo", "--no-open"}, tt.args...))
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
			files, err := filepath.Glob("*.*")
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(files, " "); got != tt.file {
				t.Fatalf("files = %q, want %q", got, tt.file)
			}
			if printed := strings.Count(stdout.String(), "\n") > 1; printed != tt.printsText {
				t.Errorf("stdout = %q, want the post text there: %t", stdout.String(), tt.printsText)
			}
			if tt.file == "" {
				return
			}
			body, err := os.ReadFile(tt.file)
			if err != nil {
				t.Fatal(err)
			}
			if len(body) == 0 || !strings.HasPrefix(strings.ToLower(string(body)), tt.opens) {
				t.Errorf("%s opens with %.40q, want %q", tt.file, body, tt.opens)
			}
			if !strings.Contains(stdout.String(), tt.file) {
				t.Errorf("stdout = %q does not name %s", stdout.String(), tt.file)
			}
		})
	}
}
