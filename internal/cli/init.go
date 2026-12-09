package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/adapter"
	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newInitCmd() *cobra.Command {
	var (
		preset      string
		adaptersCSV string
		dir         string
		dryRun      bool
		force       bool
	)

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize QA skills, agent roles, and AI client adapters in a repository",
		RunE: func(cmd *cobra.Command, args []string) error {
			selectedAdapters := strings.Split(adaptersCSV, ",")

			if shouldUseInitTUI(cmd) {
				wiz, err := runInitWizard(cmd.InOrStdin(), cmd.OutOrStdout(), initWizardResult{
					Preset:   preset,
					Adapters: adapter.Available(),
					Dir:      dir,
					DryRun:   dryRun,
				})
				if errors.Is(err, huh.ErrUserAborted) {
					fmt.Fprintln(cmd.OutOrStdout(), "Init cancelled.")
					return nil
				}
				if err != nil {
					cmd.SilenceUsage = true
					return err
				}
				preset = wiz.Preset
				selectedAdapters = wiz.Adapters
				dir = wiz.Dir
				dryRun = wiz.DryRun
			}

			res, err := engine.Init(engine.InitOptions{
				Dir:          dir,
				Preset:       preset,
				Adapters:     selectedAdapters,
				DryRun:       dryRun,
				Force:        force,
				QakitVersion: Version,
			})
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			plain := isPlainMode(globalPlain)
			mode := "applied"
			icon := "🚀"
			if res.DryRun {
				mode = "dry-run (no files written)"
				icon = "🔍"
			}
			fmt.Fprintf(out, "%sqakit init [%s] preset=%s adapters=%s dir=%s\n\n",
				headerPrefix(icon, plain), mode, res.Preset, strings.Join(res.Adapters, ","), res.Dir)

			for _, f := range res.Files {
				managedTag := "managed"
				if !f.Managed {
					managedTag = "local-overlay"
				}
				fmt.Fprintf(out, "  %-18s %-48s (%s)\n", actionBadge(f.Action, plain), f.Path, managedTag)
			}

			if !res.DryRun {
				fmt.Fprintf(out, "\n%sManifest written to .qakit.json\n", headerPrefix("📦", plain))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&preset, "preset", "ai-overlay", fmt.Sprintf("Preset to install (%s)", strings.Join(assets.AvailablePresets(), ", ")))
	cmd.Flags().StringVar(&adaptersCSV, "adapters", "all", fmt.Sprintf("Comma-separated AI client adapters (%s, all)", strings.Join(adapter.Available(), ", ")))
	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview planned file changes without writing to disk")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite existing managed files (never overwrites local AGENTS.md)")

	return cmd
}
