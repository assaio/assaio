package vcs

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Blame returns how many lines of path at HEAD each commit last touched, keyed by commit hash.
// The incremental format carries no line of the file: git reads the content, and what reaches
// this process is line counts beside each commit's own metadata, of which only the hash is kept.
//
// A path git cannot blame -- deleted or renamed away -- is an error the caller
// decides about, because "its lines did not survive" and "the read failed" are different
// facts and only the caller knows which one its report means.
func Blame(ctx context.Context, root, path string) (map[string]int64, error) {
	out, err := gitOutput(ctx, root, blameArgs(path)...)
	if err != nil {
		return nil, err
	}
	lines := map[string]int64{}
	sc := newScanner(out)
	for sc.Scan() {
		// An entry opens with "<sha> <source line> <result line> <line count>" and every other
		// line with a keyword, so a full hash in the first of four fields marks an entry.
		f := strings.Fields(sc.Text())
		if len(f) != 4 || !isHash(f[0]) {
			continue
		}
		n, err := strconv.ParseInt(f[3], 10, 64)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("git blame: an entry for %s carries no line count", f[0])
		}
		lines[f[0]] += n
	}
	return lines, sc.Err()
}

func blameArgs(path string) []string {
	return []string{"blame", "--incremental", "HEAD", "--", path}
}

// isHash reports whether s is a full object name -- 40 hex digits for SHA-1, 64 for SHA-256.
func isHash(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
