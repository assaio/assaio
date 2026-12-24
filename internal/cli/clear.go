package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/assaio/assaio/internal/humanize"
	"github.com/assaio/assaio/internal/parser"
	"github.com/assaio/assaio/internal/paths"
	"github.com/assaio/assaio/internal/store"
)

func newClearCmd() *cobra.Command {
	var all, yes, labels bool
	var olderThan, tool string
	c := &cobra.Command{
		Use:   "clear",
		Short: "Delete stored usage data (all, older-than, or per-tool)",
		Long: `Delete stored usage records. People enter session labels by hand, so no re-import can rebuild
them. --all, --older-than and --tool keep labels unless you also pass --labels. Alone or with
--all, it deletes every label, even if the session has no usage records left. If you use it
with --older-than or --tool, only the labels of sessions removed entirely are deleted.

assaio remembers which transcripts it has read. Without --older-than, clearing usage also
resets this history for every tool with --all or just the selected tool with --tool. The next
backfill rereads the affected transcripts still on disk. Records cannot return if the AI tool
has deleted their transcripts. --labels alone clears only labels and keeps the read history.
--older-than keeps that history even with --tool. A plain backfill then skips files it has
already read. Backfill rereads a file when data is appended to it, after an assaio-agent
upgrade or with 'backfill --full'. Deleted records still in the file then return.

--all also deletes the repository list, replaces the salt used to key repository paths and
clears each source's run history. It deletes rows archived during an upgrade from a version
before v0.12. It rewrites the store file so no repository name or keyed hash of a directory
path remains. --older-than, --tool and --labels keep the repositories, their displayed numbers,
the run history and the archived rows. Deleted data stays in the file's free pages until
'assaio-agent compact' rewrites it.

Clearing usage records also deletes the previous digest comparison. The next digest reports
a first run.

Without --yes, clear fails and deletes nothing. It previews deletions only if the store exists.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runClear(cmd, clearRequest{all: all, yes: yes, labels: labels, olderThan: olderThan, tool: tool})
		},
	}
	c.Flags().BoolVar(&all, "all", false, "delete all records")
	c.Flags().StringVar(&olderThan, "older-than", "", "delete records older than e.g. 90d; 0d means everything up to now")
	c.Flags().StringVar(&tool, "tool", "", "restrict to one tool ("+clearToolChoices()+")")
	c.Flags().BoolVar(&yes, "yes", false, "confirm deletion")
	c.Flags().BoolVar(&labels, "labels", false, "delete the session labels in the same scope too (never removed by the other flags)")
	return c
}

// clearRequest is what one clear invocation asks for.
type clearRequest struct {
	all, yes, labels bool
	olderThan, tool  string
}

// targetsUsage reports whether any usage-record selector was given; --labels alone deletes
// only annotations.
func (r clearRequest) targetsUsage() bool { return r.all || r.olderThan != "" || r.tool != "" }

var errClearUnconfirmed = errors.New("refusing to delete without --yes")

func runClear(cmd *cobra.Command, req clearRequest) error {
	if !req.targetsUsage() && !req.labels {
		return errors.New("specify --all, --older-than, --tool, or --labels")
	}
	if req.all && (req.olderThan != "" || req.tool != "") {
		return errors.New("--all cannot be combined with --older-than or --tool")
	}
	if req.tool != "" && !validClearTool(req.tool) {
		return fmt.Errorf("unknown tool %q (want %s)", req.tool, clearToolChoices())
	}
	before, err := clearCutoff(req.olderThan)
	if err != nil {
		return err
	}
	dbPath, err := paths.DBPath()
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(dbPath); !req.yes && errors.Is(statErr, fs.ErrNotExist) {
		return errClearUnconfirmed
	}
	if err := ensureParent(dbPath); err != nil {
		return err
	}
	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	if err := announceClear(cmd, st, req, dbPath, before); err != nil {
		return err
	}
	if !req.yes {
		return errClearUnconfirmed
	}
	deleted, err := deleteInScope(cmd, st, req, before)
	if err != nil {
		return err
	}
	return releaseDeleted(cmd, st, req, dbPath, deleted)
}

// releaseDeleted deals with what a deletion leaves in the file: the rows are gone from every
// table, but their bytes stay readable in the file, in freed pages or in the unused part of a
// page still in use. --all is an erasure, so it rewrites the file, which costs nothing once the
// store is empty. Any other scope that deleted something says so and names what removes it,
// because rewriting a store that still holds history is a cost nobody asked for. The size is
// added when whole pages came free; a small deletion frees none and leaves its bytes all the same.
func releaseDeleted(cmd *cobra.Command, st *store.Store, req clearRequest, dbPath string, deleted bool) error {
	if req.all {
		if err := st.Vacuum(cmd.Context()); err != nil {
			return fmt.Errorf("the records are deleted, but their bytes stay in %s until 'assaio-agent compact' succeeds: %w", dbPath, err)
		}
		return nil
	}
	if !deleted {
		return nil
	}
	held := ""
	if size, sizeErr := st.Size(cmd.Context()); sizeErr == nil && size.Reclaimable > 0 {
		held = " (" + humanize.Bytes(size.Reclaimable) + " in unused pages across the whole file)"
	}
	notef(cmd, "the deleted data is still in the store file%s — 'assaio-agent compact' rewrites the file without it\n", held)
	return nil
}

// deleteInScope removes what req selects, says what went, and reports whether anything did.
// --labels alone never reaches ClearScoped, where a scope with no time and no tool means every
// record.
func deleteInScope(cmd *cobra.Command, st *store.Store, req clearRequest, before time.Time) (deleted bool, err error) {
	if !req.targetsUsage() {
		n, err := st.DeleteLabels(cmd.Context())
		if err != nil {
			return false, err
		}
		outf(cmd, "deleted %d session label(s)\n", n)
		return n > 0, nil
	}
	done, err := st.ClearScoped(cmd.Context(), store.ClearScope{Before: before, Tool: req.tool, Labels: req.labels})
	if err != nil {
		return false, err
	}
	if req.labels {
		outf(cmd, "deleted %d session label(s)\n", done.Labels)
	}
	outf(cmd, "deleted %d record(s)\n", done.Records)
	if done.Archived > 0 {
		outf(cmd, "deleted %d archived pre-0.12 record(s); nothing can rebuild them\n", done.Archived)
	}
	noteln(cmd, reimportNote(before.IsZero()))
	return done.Records+done.Labels+done.Archived > 0, nil
}

// validClearTool reports whether tool is a stored tool name clear can target: a built-in
// source or an out-of-tree plugin's "plugin:<name>" namespace. Rejecting anything else
// stops a typo (e.g. "claude" for "claude-code") from silently deleting nothing while
// reporting success.
func validClearTool(tool string) bool {
	if slices.Contains(parser.Tools(), tool) {
		return true
	}
	return strings.HasPrefix(tool, parser.PluginPrefix) && len(tool) > len(parser.PluginPrefix)
}

// clearToolChoices is what --tool accepts, spelled from the depth matrix so the help text
// and the error can never name a different set than the check does.
func clearToolChoices() string {
	return strings.Join(append(parser.Tools(), parser.PluginPrefix+"<name>"), "|")
}

// clearCutoff resolves --older-than to a cutoff time, or the zero time when unset.
func clearCutoff(olderThan string) (time.Time, error) {
	if olderThan == "" {
		return time.Time{}, nil
	}
	return parseSinceAt(olderThan, time.Now())
}
