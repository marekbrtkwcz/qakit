package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newAddCmd(opts *globalOptions) *cobra.Command {
	var (
		dir    string
		dryRun bool
		force  bool
	)

	cmd := &cobra.Command{
		Use:   "add <module> [module...]",
		Short: fmt.Sprintf("➕ Attach optional QA modules to an existing repository (%s)", strings.Join(assets.AvailableModules(), ", ")),
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var modules []string
			for _, arg := range args {
				modules = append(modules, strings.Split(arg, ",")...)
			}

			res, err := engine.Add(engine.AddOptions{
				Dir:             dir,
				Modules:         modules,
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
					return exitError(ExitCodeConflicts, fmt.Errorf("add skipped %d managed file(s) with conflicts (exit code %d); re-run with --force to overwrite them", res.Conflicts, ExitCodeConflicts))
				}
				return nil
			}
			plain := isPlainMode(opts.plain, cmd.OutOrStdout())
			mode := "applied"
			icon := "🧩"
			if res.DryRun {
				mode = "dry-run (no files written)"
				icon = "🔍"
			}
			fmt.Fprintf(out, "%sqakit add [%s] preset=%s modules=%s adapters=%s dir=%s\n\n",
				headerPrefix(icon, plain), mode, res.Preset, strings.Join(res.Modules, ","), strings.Join(res.Adapters, ","), res.Dir)

			printFileResults(out, res.Files, plain)

			if res.Conflicts > 0 {
				fmt.Fprintf(out, "\n%s%d managed file(s) had local edits and were skipped. Re-run with --force to overwrite managed files.\n", headerPrefix("⚠️", plain), res.Conflicts)
			}
			printWarnings(out, res.Warnings, plain, true)
			if !res.DryRun {
				fmt.Fprintf(out, "\n%sManifest updated in .qakit.json\n", headerPrefix("📦", plain))
			}
			if res.Conflicts > 0 {
				return exitError(ExitCodeConflicts, fmt.Errorf("add skipped %d managed file(s) with conflicts (exit code %d); re-run with --force to overwrite them", res.Conflicts, ExitCodeConflicts))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview planned module changes without writing to disk")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite locally modified managed files (never overwrites local overlays)")

	return cmd
}
