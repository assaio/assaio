package codex

import "path/filepath"

// Discover returns rollout files under one Codex root. sessions is date-partitioned into
// YYYY/MM/DD directories, while archived_sessions holds its rollouts flat; both layouts are
// read under either root, and no file can match both.
func Discover(root string) ([]string, error) {
	flat, err := filepath.Glob(filepath.Join(root, "rollout-*.jsonl"))
	if err != nil {
		return nil, err
	}
	dated, err := filepath.Glob(filepath.Join(root, "*", "*", "*", "rollout-*.jsonl"))
	if err != nil {
		return nil, err
	}
	return append(flat, dated...), nil
}
