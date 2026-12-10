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
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := engine.Sync(engine.SyncOptions{
				Dir:          dir,
				DryRun:       dryRun,
				Force:        force,
				QakitVersion: resolvedVersion(),
			})
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if opts.json {
				return writeJSON(out, res)
			}
			plain := isPlainMode(opts.plain)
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

			for _, f := range res.Files {
				managedTag := "managed"
				if !f.Managed {
					managedTag = "local-overlay"
				}
				fmt.Fprintf(out, "  %-18s %-48s (%s)\n", actionBadge(f.Action, plain), f.Path, managedTag)
			}

			if res.Conflicts > 0 {
				fmt.Fprintf(out, "\n%s%d managed file(s) had local edits or already existed and were skipped. Re-run with --force to overwrite managed files.\n", headerPrefix("⚠️", plain), res.Conflicts)
			}
			for _, w := range res.Warnings {
				fmt.Fprintf(out, "\n%s%s\n", headerPrefix("⚠️", plain), w)
			}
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
