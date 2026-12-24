package cli

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/assaio/assaio/internal/humanize"
	"github.com/assaio/assaio/internal/store"
)

// announceClear says what req would take and what it leaves, before anything is deleted. The
// store is named because this command has no --db and cannot be pointed anywhere else: whoever
// believed they were clearing a copy has exactly one chance to see which file this is.
//
// A loss it cannot read is an error rather than a silent gap, since the deletion that follows
// is not reversible.
func announceClear(cmd *cobra.Command, st *store.Store, req clearRequest, dbPath string, before time.Time) error {
	verb := "clearing"
	if !req.yes {
		verb = "would clear"
	}
	if n, err := st.Count(cmd.Context()); err == nil {
		notef(cmd, "%s %s (%s records)\n", verb, dbPath, humanize.Int(n))
	} else {
		notef(cmd, "%s %s\n", verb, dbPath)
	}
	if err := announceOldest(cmd, st, req, before); err != nil {
		return err
	}
	if err := announceArchive(cmd, st, req); err != nil {
		return err
	}
	return announceLabels(cmd, st, req)
}

// announceOldest dates the history the scope would lose. Which of it a re-import can bring back
// depends on logs the tools delete on their own schedule, so the line states the bound rather
// than a count.
func announceOldest(cmd *cobra.Command, st *store.Store, req clearRequest, before time.Time) error {
	if !req.targetsUsage() {
		return nil
	}
	oldest, err := st.HistoryStart(cmd.Context(), req.tool)
	if err != nil {
		return err
	}
	if oldest.IsZero() || (!before.IsZero() && !oldest.Before(before)) {
		return nil
	}
	notef(cmd, "oldest record in scope: %s -- history older than the transcripts still on disk is gone for good once deleted\n",
		oldest.UTC().Format(time.DateOnly))
	return nil
}

// announceArchive says what happens to the pre-0.12 rows, which no other output mentions and no
// scope but --all reaches.
func announceArchive(cmd *cobra.Command, st *store.Store, req clearRequest) error {
	rows, err := st.LegacyArchiveRows(cmd.Context())
	if err != nil || rows == 0 {
		return err
	}
	if req.all {
		notef(cmd, "--all includes %d record(s) archived when upgrading a pre-0.12 store. No report reads them. No re-import can rebuild them\n", rows)
		return nil
	}
	notef(cmd, "only --all deletes the %d archived pre-0.12 record(s). No report reads them. None can be rebuilt\n", rows)
	return nil
}

// announceLabels names what --labels is about to take, or what the clear keeps. Both matter for
// the same reason: a person typed them, and no re-import rebuilds them.
func announceLabels(cmd *cobra.Command, st *store.Store, req clearRequest) error {
	n, err := st.LabelCount(cmd.Context())
	switch {
	case err != nil && req.labels:
		noteln(cmd, "could not count the session labels this will delete; they are unrecoverable either way")
		return nil
	case err != nil || n == 0:
		return err
	case !req.labels:
		notef(cmd, "kept %d session label(s) -- no re-import can rebuild them; use --labels to delete them too\n", n)
	case !req.targetsUsage():
		notef(cmd, "--labels with no other scope: deleting all %s session label(s); no re-import can rebuild them\n", humanize.Int(n))
	default:
		notef(cmd, "--labels: up to %s session label(s) in scope; no re-import can rebuild them\n", humanize.Int(n))
	}
	return nil
}

// reimportNote says when a deleted record comes back. A clear that dropped the ingest
// watermarks re-reads on the next backfill; a time-scoped one kept them, and a watermark holds
// only until its transcript changes or another build reads it.
func reimportNote(forgotInputs bool) string {
	if forgotInputs {
		return "the next 'assaio-agent backfill' re-reads the transcripts still on disk; records whose transcripts are gone do not come back"
	}
	return "a plain 'assaio-agent backfill' skips transcripts it has already read. Deleted records still in a " +
		"transcript return when more data is appended to it, after an assaio-agent upgrade or with 'backfill " +
		"--full'"
}
