package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newStatusCmd(opts *globalOptions) *cobra.Command {
	var dir string
	var recursive bool

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Report drift against .qakit.json without modifying files (non-zero exit on drift)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if recursive {
				return runStatusRecursive(cmd, opts, dir)
			}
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

			if res.Inheritance != nil {
				fmt.Fprintf(out, "Inheritance: extends=%s verify gates from %s, audit excludes from %s\n",
					res.Inheritance.Extends, res.Inheritance.VerifyFrom, strings.Join(res.Inheritance.AuditFrom, ", "))
			}

			printWarnings(out, res.Warnings, plain, false)

			if res.HasDrift() {
				return exitError(ExitCodeDrift, fmt.Errorf("drift detected (%d modified, %d outdated, %d missing, %d orphaned); run 'qakit sync' to reconcile",
					res.Modified, res.Outdated, res.Missing, res.Orphaned))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	cmd.Flags().BoolVar(&recursive, "recursive", false, "Run across the monorepo root and every workspace from the root .qakit.json \"workspaces\" globs (or auto-discovered sub-repositories)")

	return cmd
}

func runStatusRecursive(cmd *cobra.Command, opts *globalOptions, dir string) error {
	res, err := engine.StatusRecursive(engine.StatusOptions{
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
	} else {
		plain := isPlainMode(opts.plain, out)
		fmt.Fprintf(out, "%sqakit status --recursive root=%s workspaces=%d\n", headerPrefix("📊", plain), res.Root, len(res.Workspaces))
		for _, w := range res.Workspaces {
			fmt.Fprintf(out, "\n== %s ==\n", w.Dir)
			if w.Err != "" {
				fmt.Fprintf(out, "  error: %s\n", w.Err)
				continue
			}
			printStatusFiles(out, w.Status.Files, plain)
			fmt.Fprintf(out, "Summary: %d ok, %d modified, %d outdated, %d missing, %d orphaned\n",
				w.Status.OK, w.Status.Modified, w.Status.Outdated, w.Status.Missing, w.Status.Orphaned)
			if w.Status.Inheritance != nil {
				fmt.Fprintf(out, "Inheritance: extends=%s verify gates from %s, audit excludes from %s\n",
					w.Status.Inheritance.Extends, w.Status.Inheritance.VerifyFrom, strings.Join(w.Status.Inheritance.AuditFrom, ", "))
			}
			printWarnings(out, w.Status.Warnings, plain, false)
		}
	}

	if res.HasDrift() {
		return exitError(ExitCodeDrift, fmt.Errorf("drift detected across workspaces; run 'qakit sync' to reconcile"))
	}
	return nil
}
