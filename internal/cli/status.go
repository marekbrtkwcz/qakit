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
		Short: "📌 Report drift against .qakit.json without modifying files (non-zero exit on drift)",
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
				fmt.Fprintln(out, inheritanceLine(res.Inheritance.Extends, res.Inheritance.VerifyFrom, res.Inheritance.AuditFrom))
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
				fmt.Fprintln(out, inheritanceLine(w.Status.Inheritance.Extends, w.Status.Inheritance.VerifyFrom, w.Status.Inheritance.AuditFrom))
			}
			printWarnings(out, w.Status.Warnings, plain, false)
		}
	}

	if res.HasDrift() {
		return exitError(ExitCodeDrift, fmt.Errorf("drift detected across workspaces; run 'qakit sync' to reconcile"))
	}
	return nil
}

// inheritanceLine renders the provenance of an extending workspace; a source
// no manifest on the chain provides reads "(none)" rather than a blank.
func inheritanceLine(extends, verifyFrom string, auditFrom []string) string {
	gates := verifyFrom
	if gates == "" {
		gates = "(none)"
	}
	excludes := "(none)"
	if len(auditFrom) > 0 {
		// The same directory can contribute several entries; list it once.
		var dirs []string
		seen := map[string]bool{}
		for _, d := range auditFrom {
			if !seen[d] {
				seen[d] = true
				dirs = append(dirs, d)
			}
		}
		excludes = strings.Join(dirs, ", ")
	}
	return fmt.Sprintf("Inheritance: extends=%s verify gates from %s, audit excludes from %s", extends, gates, excludes)
}
