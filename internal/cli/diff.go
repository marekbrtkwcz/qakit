package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newDiffCmd(opts *globalOptions) *cobra.Command {
	var dir string

	cmd := &cobra.Command{
		Use:   "diff",
		Short: "Show unified diffs for drifted managed files without modifying disk",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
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

			plain := isPlainMode(opts.plain, cmd.OutOrStdout())
			if len(res.Entries) == 0 {
				fmt.Fprintf(out, "%sNo drift detected (preset=%s dir=%s)\n", headerPrefix("✅", plain), res.Preset, res.Dir)
				return nil
			}

			for i, entry := range res.Entries {
				if i > 0 {
					fmt.Fprintln(out)
				}
				fmt.Fprintf(out, "# %s (%s)\n%s", entry.Path, strings.ToUpper(string(entry.State)), entry.Diff)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	return cmd
}
