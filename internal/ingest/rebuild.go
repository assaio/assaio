package ingest

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/assaio/assaio/internal/store"
)

// startsRebuild decides whether a pass over inputs settles tool again from every file it has. Only a
// source whose turns several files can carry needs one to lower what is stored (store.LocalRun says
// what each kind of pass writes). A wrong yes is permanent there, because the files are then recorded
// as read, so the pass must be meant as a rebuild and must cover the source:
//
//   - it is meant as one under --full, or when the store holds no record of this build reading any
//     input of the tool: a new build, or a store whose watermarks were forgotten. Inputs that are
//     merely all new do not make one, since what this build read before them may be gone from disk;
//   - it covers the source when every input opens and no other input the store has read for the tool
//     is still on disk. A pass over one config root says nothing about the files under another.
//
// blocker names the input that kept a pass meant as a rebuild from being one.
//
// What it cannot see is a transcript that is gone: a rebuild lowers a row whose complete transcript
// was deleted while a cut copy is still on disk.
func (s *skipper) startsRebuild(ctx context.Context, st *store.Store, tool string, inputs []input) (rebuild bool, blocker string, err error) {
	if !s.full && s.hasRead(tool) {
		return false, "", nil
	}
	reading := make(map[string]bool, len(inputs))
	for _, in := range inputs {
		reading[in.path] = true
	}
	known, err := st.IngestPaths(ctx, tool)
	if err != nil {
		return false, "", err
	}
	for _, path := range known {
		if !reading[path] && onDisk(path) {
			return false, path, nil
		}
	}
	for _, in := range inputs {
		if !opens(in) {
			return false, in.path, nil
		}
	}
	return true, "", nil
}

// hasRead reports whether this build has recorded any input of tool, still on disk or not.
func (s *skipper) hasRead(tool string) bool {
	for path := range s.known {
		if s.known[path].Tool == tool {
			return true
		}
	}
	return false
}

// forget marks inputs as unread before a rebuild writes anything. flush records the ones it reads
// cleanly, so an input a stopped or failed rebuild did not reach is read by the next pass, which
// restores what a cut copy lowered in its place. The store keeps their paths: until they are read
// again, a pass over another root must still see them to know it does not cover the source.
func (s *skipper) forget(ctx context.Context, st *store.Store, inputs []input) error {
	var paths []string
	for _, in := range inputs {
		if _, ok := s.known[in.path]; ok {
			paths = append(paths, in.path)
		}
	}
	return st.ExpireInputs(ctx, paths)
}

// opens reports whether in can be opened now. One that has gone since it was signed holds nothing the
// pass could miss.
func opens(in input) bool {
	if in.statErr != nil {
		return false
	}
	f, err := os.Open(in.path)
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	return f.Close() == nil
}

// onDisk reports whether path exists. One that cannot be checked counts as existing.
func onDisk(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}
