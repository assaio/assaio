package cli

import (
	"bufio"
	"strings"

	"github.com/spf13/cobra"

	"github.com/assaio/assaio/internal/config"
	"github.com/assaio/assaio/internal/ingest"
	"github.com/assaio/assaio/internal/paths"
	"github.com/assaio/assaio/internal/plugin"
)

// initSourceHint is what a machine with no detected tool needs: the exact shape of the
// config key that points assaio somewhere else, rather than a bare "nothing found".
const initSourceHint = `No supported tool's logs were found in the default locations, and no configured parser
plugin can run.

If your logs live elsewhere, point assaio at them in config.yaml:

sources:
  claude: [/path/to/.claude/projects]
  codex:  [/path/to/.codex/sessions]

gemini, cline, copilot and agy take the same form. For a tool assaio does not read, a parser
plugin listed under plugins: can supply the records; 'assaio-agent plugins init --kind parser'
prints a starting point.

Run 'assaio-agent doctor' to see the locations that were checked, or 'assaio-agent demo'
to see a full report on bundled sample data first.`

// initPluginNotice qualifies the privacy line above it: that line describes assaio's own
// parsers, and a plugin is a program assaio neither reads nor limits.
const initPluginNotice = `A parser plugin reads whatever its own code reads; assaio stores only the
accounting fields the plugin prints.`

func newInitCmd() *cobra.Command {
	var nonInteractive bool
	c := &cobra.Command{
		Use:   "init",
		Short: "Set up a first run: show what will be read, import it, write the report",
		Long: `Walk a first run end to end: detect which supported tools have logs on this machine
and which parser plugins your config declares, print exactly what will be read or run
before doing it, import it, and write the offline Assay report.

assaio itself sends nothing off the machine and writes nothing outside its own data directory
and the report file. A parser plugin from your config is your own program: it runs with your
permissions and does whatever its code does (see PRIVACY.md). A config file is written only
if one is actually needed -- with the default log locations there is nothing to configure,
and a file that restates the defaults is one more thing to maintain.

--non-interactive skips the confirmation, for packaging smoke tests and scripted setup.

There is deliberately no --db: init imports through backfill, which only ever writes this
machine's own store, so pointing the report half elsewhere would have shown an empty first
run against a database init never filled.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runInit(cmd, nonInteractive)
		},
	}
	c.Flags().BoolVar(&nonInteractive, "non-interactive", false, "skip the confirmation prompt")
	return c
}

func runInit(cmd *cobra.Command, nonInteractive bool) error {
	home, err := paths.Home()
	if err != nil {
		return err
	}
	cfg, err := loadConfigLenient(cmd)
	if err != nil {
		return err
	}
	scans := scanSources(home, &cfg.Sources)

	// The listing is what the prompt asks about, so it goes to the prompt's stream.
	noteln(cmd, "assaio reads local session logs. On this machine it found:")
	noteln(cmd)
	found := 0
	for i := range scans {
		if scans[i].found == 0 {
			continue
		}
		found += scans[i].found
		notef(cmd, "  %-12s %s\n", scans[i].tool, strings.Join(scans[i].roots, ", "))
		notef(cmd, "  %-12s %s\n", "", scans[i].activity)
	}
	// A directory left unread matters most when nothing was found in the one that was read.
	for i := range scans {
		if scans[i].note != "" {
			noteln(cmd)
			note(cmd, scans[i].note)
		}
	}
	plugins := listParserPlugins(cmd, cfg.Plugins)
	found += plugins
	if found == 0 {
		noteln(cmd, initSourceHint)
		return nil
	}
	noteln(cmd)
	noteln(cmd, "Only accounting metadata and counts are stored. Prompts and model output are")
	noteln(cmd, "not extracted; recorded diff and file content is read transiently for counts.")
	noteln(cmd, "See PRIVACY.md.")
	if plugins > 0 {
		noteln(cmd, initPluginNotice)
	}
	noteln(cmd)

	if !nonInteractive && !confirmed(cmd) {
		noteln(cmd, "Nothing was read.")
		return nil
	}
	return importAndReport(cmd)
}

// listParserPlugins names every configured parser plugin init will run, and returns how many
// can be. A machine whose only source is a plugin is a supported setup, not an empty one.
func listParserPlugins(cmd *cobra.Command, plugins []config.PluginConfig) int {
	runnable := 0
	for _, pc := range plugins {
		resolved, err := plugin.Resolve(pc)
		if err != nil {
			notef(cmd, "  %v\n", err)
			continue
		}
		runnable++
		notef(cmd, "  %-12s %s\n", "plugin:"+pc.Name, resolved.Command)
		notef(cmd, "  %-12s %s\n", "", "a parser plugin from your config; it runs as your own program")
	}
	return runnable
}

// confirmed asks once before anything is read. A first run is the moment a user most wants
// to know what a tool is about to touch, so the default is to stop.
func confirmed(cmd *cobra.Command) bool {
	note(cmd, "Read these and build a report? [y/N] ")
	line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if err != nil && line == "" {
		return false
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes"
}

// importAndReport runs the two commands a first run would otherwise have to discover, and
// ends on the one thing a new user can act on: a file to open.
func importAndReport(cmd *cobra.Command) error {
	if err := runBackfill(cmd, ingest.Options{}, outf); err != nil {
		return err
	}
	outln(cmd)
	outln(cmd, "imported.")
	since, output := "30d", dashboardDefaultOutput
	if err := runDashboard(cmd, &since, &output); err != nil {
		return err
	}
	noteln(cmd)
	notef(cmd, "Next: open %s\n", output)
	noteln(cmd, "Then: 'assaio-agent status' for the terminal overview, 'assaio-agent analyze'")
	noteln(cmd, "for the metric verdicts, and 'assaio-agent doctor' for what assaio can and")
	noteln(cmd, "cannot see.")
	return nil
}
