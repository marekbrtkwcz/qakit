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
		Short: fmt.Sprintf("Attach optional QA modules to an existing repository (%s)", strings.Join(assets.AvailableModules(), ", ")),
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var modules []string
			for _, arg := range args {
				modules = append(modules, strings.Split(arg, ",")...)
			}

			res, err := engine.Add(engine.AddOptions{
				Dir:          dir,
				Modules:      modules,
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
			icon := "🧩"
			if res.DryRun {
				mode = "dry-run (no files written)"
				icon = "🔍"
			}
			fmt.Fprintf(out, "%sqakit add [%s] preset=%s modules=%s adapters=%s dir=%s\n\n",
				headerPrefix(icon, plain), mode, res.Preset, strings.Join(res.Modules, ","), strings.Join(res.Adapters, ","), res.Dir)

			for _, f := range res.Files {
				managedTag := "managed"
				if !f.Managed {
					managedTag = "local-overlay"
				}
				fmt.Fprintf(out, "  %-18s %-48s (%s)\n", actionBadge(f.Action, plain), f.Path, managedTag)
			}

			if res.Conflicts > 0 {
				fmt.Fprintf(out, "\n%s%d managed file(s) had local edits and were skipped. Re-run with --force to overwrite managed files.\n", headerPrefix("⚠️", plain), res.Conflicts)
			}
			for _, w := range res.Warnings {
				fmt.Fprintf(out, "\n%s%s\n", headerPrefix("⚠️", plain), w)
			}
			if !res.DryRun {
				fmt.Fprintf(out, "\n%sManifest updated in .qakit.json\n", headerPrefix("📦", plain))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview planned module changes without writing to disk")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite locally modified managed files (never overwrites local overlays)")

	return cmd
}
