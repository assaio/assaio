package codex

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDiscover(t *testing.T) {
	const name = "rollout-2026-07-01T09-00-00-abc.jsonl"
	dated := filepath.Join("2026", "07", "01", name)
	for _, tc := range []struct {
		name  string
		files []string
		want  []string
	}{
		{name: "empty root"},
		{name: "date-partitioned", files: []string{dated}, want: []string{dated}},
		{name: "flat", files: []string{name}, want: []string{name}},
		{name: "both layouts, each file once", files: []string{dated, name}, want: []string{dated, name}},
		{name: "other files and depths", files: []string{"history.jsonl", filepath.Join("2026", name), filepath.Join("2026", "07", name)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for _, f := range tc.files {
				path := filepath.Join(root, f)
				if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := Discover(root)
			if err != nil {
				t.Fatal(err)
			}
			for i := range got {
				if got[i], err = filepath.Rel(root, got[i]); err != nil {
					t.Fatal(err)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("Discover() = %v, want %v", got, tc.want)
			}
		})
	}
}
