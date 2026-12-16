package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newTraceCmd(opts *globalOptions) *cobra.Command {
	var (
		dir      string
		plansDir string
		strict   bool
		since    string
	)

	cmd := &cobra.Command{
		Use:   "trace",
		Short: "🔗 Verify traceability between test plans (CP-*, NB-*, SD-*) and test code",
		Long: "Scans markdown test plans under <dir>/docs/test-plans (excluding TEMPLATE.md) for\n" +
			"scenario IDs (CP-*, NB-*, SD-*) and cross-references them against test files.\n\n" +
			"Exits 0 when every critical-path scenario (CP-*) is referenced in test code and no\n" +
			"orphaned IDs exist (test IDs absent from every plan always fail; --strict also fails\n" +
			"on uncovered NB-*/SD-* scenarios), and exits 2 otherwise.\n\n" +
			"With --since <ref>, only scenarios whose plan file changed since the ref count as\n" +
			"uncovered — the PR view: new plan scenarios must be covered, and test IDs left\n" +
			"pointing at removed scenarios are reported as orphaned.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			res, err := engine.Trace(engine.TraceOptions{
				Dir:      dir,
				PlansDir: plansDir,
				Strict:   strict,
				Since:    since,
			})
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if opts.json {
				if err := writeJSON(out, res); err != nil {
					return err
				}
				if !res.Passed {
					return exitError(ExitCodeDrift, fmt.Errorf("traceability check failed: %d uncovered scenario(s), %d orphaned", len(res.Uncovered), len(res.Orphaned)))
				}
				return nil
			}

			plain := isPlainMode(opts.plain, out)
			printTrace(out, res, plain, strict)
			if !res.Passed {
				return exitError(ExitCodeDrift, fmt.Errorf("traceability check failed: %d uncovered scenario(s), %d orphaned (exit code %d)", len(res.Uncovered), len(res.Orphaned), ExitCodeDrift))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory")
	cmd.Flags().StringVar(&plansDir, "plans", engine.DefaultTracePlansDir, "Directory containing markdown test plans (relative to --dir unless absolute)")
	cmd.Flags().BoolVar(&strict, "strict", false, "Fail on uncovered NB-*/SD-* scenarios (not only CP-*); orphaned test IDs always fail")
	cmd.Flags().StringVar(&since, "since", "", "Git ref scoping the PR view: only scenarios whose plan file changed since the ref count as uncovered (orphaned IDs are always reported)")
	return cmd
}

func traceSinceSuffix(since string) string {
	if since == "" {
		return ""
	}
	return " since=" + since
}

func printTrace(out io.Writer, res engine.TraceResult, plain, strict bool) {
	fmt.Fprintf(out, "%sqakit trace dir=%s plans=%s%s\n\n", headerPrefix("🔗", plain), res.Dir, res.PlansDir, traceSinceSuffix(res.Since))
	if res.Since != "" {
		fmt.Fprintf(out, "  Since:     %s (only changed plan scenarios count as uncovered)\n", res.Since)
	}
	if res.PlanFiles == 0 && len(res.Orphaned) == 0 {
		fmt.Fprintf(out, "%sNo test plan files found under %s (TEMPLATE.md is ignored).\n", headerPrefix("ℹ️", plain), res.PlansDir)
		return
	}
	fmt.Fprintf(out, "  Plans:     %d file(s), %d planned scenario(s)\n", res.PlanFiles, res.TotalPlanned)
	fmt.Fprintf(out, "  Tests:     %d test file(s) scanned\n", res.TestFiles)
	fmt.Fprintf(out, "  Coverage:  %d/%d (%.1f%%)\n", res.CoveredCount, res.TotalPlanned, res.CoveragePct)

	if len(res.Uncovered) > 0 {
		fmt.Fprintln(out, "\nUncovered scenarios:")
		for _, sc := range res.Uncovered {
			severity := "WARN"
			if sc.Prefix == "CP" || strict {
				severity = "MISSING"
			}
			fmt.Fprintf(out, "  %-8s %-10s (from %s)\n", severity, sc.ID, strings.Join(sc.PlanFiles, ", "))
		}
	}
	if len(res.Orphaned) > 0 {
		fmt.Fprintln(out, "\nOrphaned test IDs (not in any test plan):")
		for _, sc := range res.Orphaned {
			fmt.Fprintf(out, "  ORPHAN   %-10s (%s)\n", sc.ID, strings.Join(sc.TestRefs, ", "))
		}
	}
	if res.Passed {
		fmt.Fprintf(out, "\n%sTraceability check passed.\n", headerPrefix("✅", plain))
	}
}
