package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/assaio/assaio/internal/analyze"
	"github.com/assaio/assaio/internal/pseudonym"
	"github.com/assaio/assaio/internal/snapshot"
	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/version"
)

func newExportCmd() *cobra.Command {
	var since, output string
	var steps bool
	c := &cobra.Command{
		Use:   "export",
		Short: "Write a window's stored records as a versioned NDJSON snapshot",
		Long: `Write one NDJSON document (schema ` + snapshot.Schema + `). The first line is a manifest. It is
followed by one line per usage record in the window and one per session. With --steps, each
stored step also gets a line.

The manifest lists the window, the price table and what each source records. It counts unpriced
usage records, records with no token counter, records from sources that record no lines and
records that cannot be assigned to a single repository. It gives the measurement layer of each
of those counts and of each figure on a usage, session or step line (activity or output).
Unknown prices and counters a source does not record appear as null, never 0. Costs are
API-equivalent estimates. They are not bills.

A session line gives the start class (terminal, scripted, unrecognized, mixed or startless) in
place of the recorded start value. A usage line keeps the source's name for how the run started.
Each file covers one store, and joining files from several machines into a per-person table is
not a supported use.

Each snapshot includes everything stored for its window. A later snapshot of the same window
replaces it. Project, skill and sub-agent names are pseudonyms unless privacy.anonymize is false.
Session ids, model names, timestamps and each source's own name for how a run was started are
exported unchanged. The file is pseudonymised but not anonymous. Export omits Git branches,
directory paths, session labels and repository keys. It refuses stores with team members' rows.
Nothing leaves the machine.`,
		Example: `  assaio-agent export --since 30d > usage.ndjson
  assaio-agent export --since 90d --output usage.ndjson
  assaio-agent export --steps`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runExport(cmd, since, output, steps)
		},
	}
	c.Flags().StringVar(&since, "since", "30d", "time window, e.g. 7d")
	c.Flags().StringVar(&output, "output", "", "replace this file in one step instead of writing to stdout")
	c.Flags().BoolVar(&steps, "steps", false, "include one line per stored step")
	// Not addDBFlag: its help offers a team-server store, which export refuses.
	c.Flags().String("db", "", "override the store path")
	return c
}

func runExport(cmd *cobra.Command, since, output string, steps bool) error {
	cfg, err := loadConfig(cmd)
	if err != nil {
		return err
	}
	if !cmd.Flags().Changed("since") {
		since = cfg.Since
	}
	now := time.Now()
	start, err := parseSinceAt(since, now)
	if err != nil {
		return err
	}
	st, err := openReportStore(cmd)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	snap, err := snapshot.Take(cmd.Context(), st, &snapshot.Options{
		Since: start, Now: now, Build: version.Version, Steps: steps,
		Project: projectPseudonym(cfg.Privacy.Anonymize), Label: labelPseudonym(cfg.Privacy.Anonymize),
	})
	if errors.Is(err, store.ErrMemberRows) {
		return errors.New("export is local-only and cannot read member rows from a team store")
	}
	if err != nil {
		return err
	}
	if len(snap.Usage) == 0 {
		cmd.PrintErrln("note: " + emptyStoreHint(cmd, "No usage found in this window."))
	}
	if output == "" {
		return snap.Write(cmd.OutOrStdout())
	}
	if err := writeSnapshotFile(output, snap); err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.ErrOrStderr(), "wrote %d usage, %d session and %d step records to %s\n",
		len(snap.Usage), len(snap.Sessions), len(snap.Steps), output)
	return err
}

// labelPseudonym renames a skill or sub-agent type the way projectPseudonym renames a project:
// both are names somebody chose.
func labelPseudonym(anonymize bool) func(string) string {
	if !anonymize {
		return nil
	}
	return func(name string) string { return pseudonym.For(analyze.PseudonymSkill, name) }
}

// writeSnapshotFile replaces path in one rename, so a reader never opens half a document and a
// failed export leaves the previous one in place.
func writeSnapshotFile(path string, snap *snapshot.Snapshot) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".assaio-export-*") // created with mode 0600
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()
	if err := snap.Write(f); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
