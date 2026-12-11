package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newOverlayCmd(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "overlay",
		Short: "Inspect and update the external team overlay pin (.qakit.overlay.lock)",
	}
	cmd.AddCommand(newOverlayUpdateCmd(opts))
	return cmd
}

func newOverlayUpdateCmd(opts *globalOptions) *cobra.Command {
	var dir string

	cmd := &cobra.Command{
		Use:   "update",
		Short: "Fetch the latest overlay commit, refresh .qakit.overlay.lock, and re-sync managed files",
		Long: "Moves the overlay pin to the current upstream commit and re-applies the overlay.\n" +
			"Status, diff, sync, and the git hooks stay on the locked commit and work offline;\n" +
			"only this explicit command moves the pin.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := engine.OverlayUpdate(engine.OverlayUpdateOptions{
				Dir:             dir,
				QakitVersion:    resolvedVersion(),
				OverlayApprover: overlayApprover(cmd, opts, false),
			})
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if opts.json {
				if err := writeJSON(out, res); err != nil {
					return err
				}
				if res.Conflicts > 0 {
					return exitError(ExitCodeConflicts, fmt.Errorf("overlay update skipped %d managed file(s) with conflicts (exit code %d); re-run 'qakit sync --force' to overwrite them", res.Conflicts, ExitCodeConflicts))
				}
				return nil
			}

			plain := isPlainMode(opts.plain)
			switch {
			case res.Local:
				fmt.Fprintf(out, "%soverlay %s is a local directory; no commit to pin — re-applied current content\n", headerPrefix("📁", plain), res.Source)
			case res.Changed:
				fmt.Fprintf(out, "%soverlay %s: pin moved %s -> %s\n", headerPrefix("🔒", plain), res.Source, shortSHA(res.PreviousCommit), shortSHA(res.Commit))
			default:
				fmt.Fprintf(out, "%soverlay %s already pinned to %s (up to date)\n", headerPrefix("🔒", plain), res.Source, shortSHA(res.Commit))
			}
			if !res.Local {
				fmt.Fprintf(out, "  lockfile: .qakit.overlay.lock\n")
			}

			printFileResults(out, res.Files, plain)

			if res.Conflicts > 0 {
				fmt.Fprintf(out, "\n%s%d managed file(s) had local edits or already existed and were skipped. Re-run 'qakit sync --force' to overwrite managed files.\n", headerPrefix("⚠️", plain), res.Conflicts)
				return exitError(ExitCodeConflicts, fmt.Errorf("overlay update skipped %d managed file(s) with conflicts (exit code %d); re-run 'qakit sync --force' to overwrite them", res.Conflicts, ExitCodeConflicts))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	return cmd
}

// shortSHA renders the first 12 characters of a commit SHA (or the input when
// it is not a SHA, e.g. an empty previous pin).
func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	if sha == "" {
		return "none"
	}
	return sha
}
