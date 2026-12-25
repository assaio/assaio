package cli

import (
	"github.com/spf13/cobra"

	"github.com/assaio/assaio/internal/ingest"
	"github.com/assaio/assaio/internal/paths"
	"github.com/assaio/assaio/internal/store"
)

func newBackfillCmd() *cobra.Command {
	var full bool
	c := &cobra.Command{
		Use:   "backfill",
		Short: "Import all historical local session logs into the store",
		Long: `Import local session logs into the store. Inputs this build already parsed
unchanged are skipped and reported as unchanged=, so a repeat run costs almost nothing.

A new build re-reads every input once to pick up signals the previous parser could not
read. Use --full to force the same re-read on the current build -- useful when working on
a parser. No pass lowers token counts. For Claude Code, only a full re-read can lower
activity counts or reliably correct a stored name. Every log root must be listed
and every file must open, both for --full and for a build's first pass over that
source. This command reports a blocked full re-read only for Claude Code. Several
transcripts can carry one turn. Other passes can raise counts, update step rows,
fill in missing names and move times earlier, never later. Names include the model,
project, entrypoint, branch, skill, sub-agent type and cache-miss reason.
For built-in sources except Claude Code, one log supplies each turn's activity
counts. A re-read replaces those counts, names and times. Activity counts can
rise or fall. Token counts never fall. Activity counts cover changed lines,
edits, tool calls by purpose, tool errors, denials, compactions and rework.
For Codex CLI copies, the log that continues past a turn sets its activity counts.
Codex CLI activity after the last token count stays on the last closed turn
until the next turn closes. The next read moves that activity to its own row.
backfill reports the earlier row under restated-down=.
For exec parser plugins the first write wins. Later passes leave counts unchanged.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runBackfill(cmd, ingest.Options{Full: full}, outf)
		},
	}
	c.Flags().BoolVar(&full, "full", false, "re-read every input, including those already read")
	return c
}

// printer is outf or notef: an import is the result of backfill and init, and only progress for a
// command whose stdout carries something else.
type printer func(cmd *cobra.Command, format string, args ...any)

func runBackfill(cmd *cobra.Command, opts ingest.Options, say printer) error {
	home, err := paths.Home()
	if err != nil {
		return err
	}
	dbPath, err := paths.DBPath()
	if err != nil {
		return err
	}
	if err := ensureParent(dbPath); err != nil {
		return err
	}
	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	cfg, err := loadConfigLenient(cmd)
	if err != nil {
		return err
	}
	opts.TraceHorizonDays = cfg.Trace.HorizonDays
	results, err := ingest.Run(cmd.Context(), home, st, cfg.Sources, cfg.Plugins, opts)
	if err != nil {
		return err
	}
	printBackfillResults(cmd, say, results)
	warnings, err := driftWarnings(cmd.Context(), st)
	if err != nil {
		return err
	}
	printDriftWarnings(cmd, warnings)
	return nil
}

func printBackfillResults(cmd *cobra.Command, say printer, results []ingest.Result) {
	pruned := false
	var restated restateTotals
	for i := range results {
		r := &results[i]
		restated.add(r)
		say(cmd, "%-12s  files=%d", r.Tool, r.Files)
		if r.Unchanged != 0 {
			say(cmd, "  unchanged=%d", r.Unchanged)
		}
		say(cmd, "  records=%d  inserted=%d", r.Records, r.Inserted)
		if r.Steps != 0 {
			say(cmd, "  steps=%d", r.Steps)
		}
		if r.HorizonSteps != 0 {
			say(cmd, "  steps-past-horizon=%d", r.HorizonSteps)
		}
		if r.PrunedSteps != 0 {
			say(cmd, "  steps-pruned=%d", r.PrunedSteps)
			pruned = true
		}
		if r.Skipped != 0 {
			say(cmd, "  skipped=%d", r.Skipped)
		}
		if r.Lowered != 0 {
			say(cmd, "  restated-down=%d", r.Lowered)
		}
		if r.Identity.Rows != 0 {
			say(cmd, "  identity-changed=%d", r.Identity.Rows)
		}
		if r.Identity.Kept != 0 {
			say(cmd, "  identity-kept=%d", r.Identity.Kept)
		}
		if r.StepsChanged != 0 {
			say(cmd, "  steps-changed=%d", r.StepsChanged)
		}
		if r.Failed != 0 {
			say(cmd, "  failed=%d", r.Failed)
		}
		say(cmd, "\n")
		if r.Blocker != "" {
			noteln(cmd, r.Tool+": this pass could not lower stored activity counts (lines, edits, tool calls and compactions) because "+r.Blocker+
				" was not read — it is outside the log roots or cannot be opened. Step rows still update. Token counts never drop. List every root under 'sources' and run 'assaio-agent backfill --full'")
		}
	}
	// Deleting rows frees pages inside the file without shrinking it.
	if pruned {
		noteln(cmd, "steps-pruned is the whole run's, not that source's: the horizon is applied to the store in one pass, which cannot say whose history went")
		noteln(cmd, "pruned steps free pages inside the store without shrinking it — run 'assaio-agent compact' to reclaim them")
	}
	restated.print(cmd)
}
