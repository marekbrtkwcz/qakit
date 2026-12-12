package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newStatusCmd(opts *globalOptions) *cobra.Command {
	var dir string

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Report drift against .qakit.json without modifying files (non-zero exit on drift)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := engine.Status(engine.StatusOptions{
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
				if res.HasDrift() {
					return exitError(ExitCodeDrift, fmt.Errorf("drift detected (%d modified, %d outdated, %d missing, %d orphaned); run 'qakit sync' to reconcile",
						res.Modified, res.Outdated, res.Missing, res.Orphaned))
				}
				return nil
			}
			plain := isPlainMode(opts.plain, cmd.OutOrStdout())
			modulesPart := ""
			if len(res.Modules) > 0 {
				modulesPart = " modules=" + strings.Join(res.Modules, ",")
			}
			fmt.Fprintf(out, "%sqakit status preset=%s%s adapters=%s dir=%s\n\n",
				headerPrefix("📊", plain), res.Preset, modulesPart, strings.Join(res.Adapters, ","), res.Dir)

			printStatusFiles(out, res.Files, plain)

			fmt.Fprintf(out, "\nSummary: %d ok, %d modified, %d outdated, %d missing, %d orphaned\n",
				res.OK, res.Modified, res.Outdated, res.Missing, res.Orphaned)

			printWarnings(out, res.Warnings, plain, false)

			if res.HasDrift() {
				return exitError(ExitCodeDrift, fmt.Errorf("drift detected (%d modified, %d outdated, %d missing, %d orphaned); run 'qakit sync' to reconcile",
					res.Modified, res.Outdated, res.Missing, res.Orphaned))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")

	return cmd
}
