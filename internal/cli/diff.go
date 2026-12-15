package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newDiffCmd(opts *globalOptions) *cobra.Command {
	var (
		dir       string
		recursive bool
	)

	cmd := &cobra.Command{
		Use:   "diff",
		Short: "📝 Show unified diffs for drifted managed files without modifying disk",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if recursive {
				return runDiffRecursive(cmd, opts, dir)
			}
			res, err := engine.Diff(engine.DiffOptions{
				Dir:             dir,
				OverlayApprover: overlayApprover(cmd, opts, false),
			})
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if opts.json {
				return writeJSON(out, res)
			}
			return printDiffEntries(out, res, isPlainMode(opts.plain, out))
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	cmd.Flags().BoolVar(&recursive, "recursive", false, "Preview drift in the monorepo root and every workspace from the root .qakit.json \"workspaces\" globs (or auto-discovered sub-repositories); exits clean like the single-repository preview")
	return cmd
}

func runDiffRecursive(cmd *cobra.Command, opts *globalOptions, dir string) error {
	res, err := engine.DiffRecursive(engine.DiffOptions{
		Dir:             dir,
		OverlayApprover: overlayApprover(cmd, opts, false),
	})
	if err != nil {
		return err
	}

	out := cmd.OutOrStdout()
	if opts.json {
		return writeJSON(out, res)
	}
	plain := isPlainMode(opts.plain, out)
	fmt.Fprintf(out, "%sqakit diff --recursive root=%s workspaces=%d\n", headerPrefix("📝", plain), res.Root, len(res.Workspaces))
	for _, w := range res.Workspaces {
		fmt.Fprintf(out, "\n== %s ==\n", w.Dir)
		if w.Err != "" {
			fmt.Fprintf(out, "  error: %s\n", w.Err)
			continue
		}
		if perr := printDiffEntries(out, w.Diff, plain); perr != nil {
			return perr
		}
	}
	return nil
}

// printDiffEntries renders one diff preview. An empty drift list is still shown
// so a recursive run always answers for every workspace.
func printDiffEntries(out io.Writer, res engine.DiffResult, plain bool) error {
	if len(res.Entries) == 0 {
		fmt.Fprintf(out, "%sNo drift detected (preset=%s)\n", headerPrefix("✅", plain), res.Preset)
		return nil
	}
	for i, entry := range res.Entries {
		if i > 0 {
			fmt.Fprintln(out)
		}
		fmt.Fprintf(out, "# %s (%s)\n%s", entry.Path, strings.ToUpper(string(entry.State)), entry.Diff)
	}
	return nil
}
