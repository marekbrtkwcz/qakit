package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newSyncCmd(opts *globalOptions) *cobra.Command {
	var (
		dir    string
		dryRun bool
		force  bool
	)

	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Safely update managed qakit files using .qakit.json SHA-256 digests",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := engine.Sync(engine.SyncOptions{
				Dir:             dir,
				DryRun:          dryRun,
				Force:           force,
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
					return exitError(ExitCodeConflicts, fmt.Errorf("sync skipped %d managed file(s) with conflicts (exit code %d); re-run with --force to overwrite them", res.Conflicts, ExitCodeConflicts))
				}
				return nil
			}
			plain := isPlainMode(opts.plain, cmd.OutOrStdout())
			mode := "applied"
			icon := "🔄"
			if res.DryRun {
				mode = "dry-run (no files written)"
				icon = "🔍"
			}
			modulesPart := ""
			if len(res.Modules) > 0 {
				modulesPart = " modules=" + strings.Join(res.Modules, ",")
			}
			fmt.Fprintf(out, "%sqakit sync [%s] preset=%s%s adapters=%s dir=%s\n\n",
				headerPrefix(icon, plain), mode, res.Preset, modulesPart, strings.Join(res.Adapters, ","), res.Dir)

			printFileResults(out, res.Files, plain)

			if res.Conflicts > 0 {
				fmt.Fprintf(out, "\n%s%d managed file(s) had local edits or already existed and were skipped. Re-run with --force to overwrite managed files.\n", headerPrefix("⚠️", plain), res.Conflicts)
			}
			printWarnings(out, res.Warnings, plain, true)
			if res.Conflicts > 0 {
				return exitError(ExitCodeConflicts, fmt.Errorf("sync skipped %d managed file(s) with conflicts (exit code %d); re-run with --force to overwrite them", res.Conflicts, ExitCodeConflicts))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview sync actions without writing to disk")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite locally modified managed files (never overwrites AGENTS.md)")

	return cmd
}
