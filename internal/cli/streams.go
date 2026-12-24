package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// The out helpers print a command's result to stdout; the note helpers print what is said about
// it (warnings, hints, progress, prompts) to stderr, so a redirect or a pipe carries only the
// result. Cobra's own Print methods are not used: without a SetOut call they write to stderr.

func out(cmd *cobra.Command, args ...any) { _, _ = fmt.Fprint(cmd.OutOrStdout(), args...) }

func outf(cmd *cobra.Command, format string, args ...any) {
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), format, args...)
}

func outln(cmd *cobra.Command, args ...any) { _, _ = fmt.Fprintln(cmd.OutOrStdout(), args...) }

func note(cmd *cobra.Command, args ...any) { _, _ = fmt.Fprint(cmd.ErrOrStderr(), args...) }

func notef(cmd *cobra.Command, format string, args ...any) {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), format, args...)
}

func noteln(cmd *cobra.Command, args ...any) { _, _ = fmt.Fprintln(cmd.ErrOrStderr(), args...) }
