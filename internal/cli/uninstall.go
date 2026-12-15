package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newUninstallCmd(opts *globalOptions) *cobra.Command {
	var (
		dir        string
		dryRun     bool
		force      bool
		cleanHooks bool
	)

	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "🚮 Remove qakit-managed files and .qakit.json while preserving AGENTS.md and local overlays",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := engine.Uninstall(engine.UninstallOptions{
				Dir:        dir,
				DryRun:     dryRun,
				Force:      force,
				CleanHooks: cleanHooks,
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
					return exitError(ExitCodeConflicts, fmt.Errorf("uninstall skipped %d locally modified managed file(s) (exit code %d); re-run with --force to remove them", res.Conflicts, ExitCodeConflicts))
				}
				return nil
			}

			plain := isPlainMode(opts.plain, cmd.OutOrStdout())
			mode := "applied"
			icon := "🧹"
			if res.DryRun {
				mode = "dry-run (no files removed)"
				icon = "🔍"
			}
			fmt.Fprintf(out, "%sqakit uninstall [%s] preset=%s dir=%s\n\n",
				headerPrefix(icon, plain), mode, res.Preset, res.Dir)

			printFileResults(out, res.Files, plain)
			if len(res.HooksCleaned) > 0 {
				fmt.Fprintln(out)
				for _, c := range res.HooksCleaned {
					fmt.Fprintf(out, "%s%s\n", headerPrefix("🪝", plain), c)
				}
			}
			printWarnings(out, res.Warnings, plain, true)

			if res.Conflicts > 0 {
				fmt.Fprintf(out, "\n%s%d managed file(s) had local edits and were preserved (.qakit.json kept). Re-run with --force to remove them.\n", headerPrefix("⚠️", plain), res.Conflicts)
				return exitError(ExitCodeConflicts, fmt.Errorf("uninstall skipped %d locally modified managed file(s) (exit code %d); re-run with --force to remove them", res.Conflicts, ExitCodeConflicts))
			}
			if !res.DryRun && res.ManifestRemoved {
				fmt.Fprintf(out, "\n%sRemoved .qakit.json (local overlays like AGENTS.md were preserved).\n", headerPrefix("📦", plain))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview file removals without modifying disk")
	cmd.Flags().BoolVar(&force, "force", false, "Remove locally modified managed files (never removes AGENTS.md or managed:false files)")
	cmd.Flags().BoolVar(&cleanHooks, "clean-hooks", false, "Also strip qakit hook entries from .claude/settings.json and unset git core.hooksPath=.githooks")

	return cmd
}
