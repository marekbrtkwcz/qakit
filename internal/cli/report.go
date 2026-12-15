package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newReportCmd(opts *globalOptions) *cobra.Command {
	var (
		dir           string
		last          int
		compare       int
		recursive     bool
		summaryPath   string
		htmlPath      string
		githubSummary bool
		junitPaths    []string
		allureDir     string
		pyramid       bool
	)

	cmd := &cobra.Command{
		Use:   "report",
		Short: "📊 Summarize local verify/audit/check trends from .qakit/history.jsonl (offline)",
		Long: "Reads opt-in local run history from <dir>/.qakit/history.jsonl and summarizes pass rate,\n" +
			"most frequent flaky/failed/quarantined gates, and waiver count trends over recent runs.\n\n" +
			"No data ever leaves the repository. Start recording with `--record` on verify, audit, or check.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if recursive {
				return runReportRecursive(cmd, opts, dir, last)
			}
			res, err := engine.Report(engine.ReportOptions{
				Dir:        dir,
				Last:       last,
				Compare:    compare,
				JUnitPaths: junitPaths,
				AllureDir:  allureDir,
				Pyramid:    pyramid,
			})
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if opts.json {
				return writeJSON(out, res)
			}
			if summaryPath != "" {
				if err := writeReportFile(summaryPath, func(w io.Writer) error {
					return engine.WriteReportMarkdown(w, res)
				}); err != nil {
					return fmt.Errorf("write Markdown summary: %w", err)
				}
			}
			if htmlPath != "" {
				if err := writeReportFile(htmlPath, func(w io.Writer) error {
					return engine.WriteReportHTML(w, res)
				}); err != nil {
					return fmt.Errorf("write HTML report: %w", err)
				}
			}
			if githubSummary {
				if ghPath := strings.TrimSpace(os.Getenv("GITHUB_STEP_SUMMARY")); ghPath != "" {
					var buf bytes.Buffer
					if err := engine.WriteReportMarkdown(&buf, res); err != nil {
						return fmt.Errorf("render GitHub step summary: %w", err)
					}
					buf.WriteByte('\n')
					f, openErr := os.OpenFile(ghPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
					if openErr != nil {
						return fmt.Errorf("open GITHUB_STEP_SUMMARY: %w", openErr)
					}
					_, writeErr := f.Write(buf.Bytes())
					closeErr := f.Close()
					if writeErr != nil {
						return fmt.Errorf("write GITHUB_STEP_SUMMARY: %w", writeErr)
					}
					if closeErr != nil {
						return fmt.Errorf("close GITHUB_STEP_SUMMARY: %w", closeErr)
					}
				}
			}
			printReport(out, res, isPlainMode(opts.plain, out))
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit/history.jsonl")
	cmd.Flags().IntVar(&last, "last", engine.DefaultReportWindow, "Number of most recent runs to aggregate")
	cmd.Flags().IntVar(&compare, "compare", 0, "Compare the latest N runs (\"after\") with the N runs before them (\"before\"): pass-rate delta, new flaky gates, new failures (release review)")
	cmd.Flags().StringVar(&summaryPath, "summary", "", "Write a GitHub-Flavored Markdown summary to this path")
	cmd.Flags().StringVar(&htmlPath, "html", "", "Write a self-contained single-file HTML report (no external assets) to this path")
	cmd.Flags().BoolVar(&githubSummary, "github-summary", false, "Append the Markdown summary to $GITHUB_STEP_SUMMARY when set")
	cmd.Flags().StringSliceVar(&junitPaths, "junit", nil, "JUnit XML file(s) or directory(ies) to analyze for per-test-case flakiness and slowest cases (repeatable)")
	cmd.Flags().StringVar(&allureDir, "allure", "", "Write Allure 2 result files (one per unique test case) to this directory from the --junit input; render HTML with the Allure CLI (allure serve <dir>). Requires --junit")
	cmd.Flags().BoolVar(&pyramid, "pyramid", false, "Include static test-pyramid distribution (unit / api / e2e / perf) and inverted-pyramid warning")
	cmd.Flags().BoolVar(&recursive, "recursive", false, "Report the monorepo root and every workspace from the root .qakit.json \"workspaces\" globs (or auto-discovered sub-repositories); a workspace without recorded history reports as empty")
	cmd.MarkFlagsMutuallyExclusive("recursive", "summary")
	cmd.MarkFlagsMutuallyExclusive("recursive", "html")
	cmd.MarkFlagsMutuallyExclusive("recursive", "github-summary")
	cmd.MarkFlagsMutuallyExclusive("recursive", "junit")
	cmd.MarkFlagsMutuallyExclusive("recursive", "allure")
	cmd.MarkFlagsMutuallyExclusive("recursive", "pyramid")
	return cmd
}

func runReportRecursive(cmd *cobra.Command, opts *globalOptions, dir string, last int) error {
	res, err := engine.ReportRecursive(engine.ReportOptions{
		Dir:  dir,
		Last: last,
	})
	if err != nil {
		return err
	}

	out := cmd.OutOrStdout()
	if opts.json {
		return writeJSON(out, res)
	}
	plain := isPlainMode(opts.plain, out)
	fmt.Fprintf(out, "%sqakit report --recursive root=%s workspaces=%d\n", headerPrefix("📊", plain), res.Root, len(res.Workspaces))
	for _, w := range res.Workspaces {
		fmt.Fprintf(out, "\n== %s ==\n", w.Dir)
		if w.Err != "" {
			fmt.Fprintf(out, "  error: %s\n", w.Err)
			continue
		}
		printReport(out, w.Report, plain)
	}
	return nil
}

// printReport renders one repository's local run history. A repository that
// never opted into recording is reported as such, not as an error.
func printReport(out io.Writer, res engine.ReportResult, plain bool) {
	fmt.Fprintf(out, "%sqakit report dir=%s\n\n", headerPrefix("📊", plain), res.Dir)
	if (!res.Exists || res.TotalRuns == 0) && res.JUnit == nil && res.Pyramid == nil {
		fmt.Fprintf(out, "%sNo local history recorded yet at %s.\n", headerPrefix("ℹ️", plain), res.HistoryPath)
		fmt.Fprintln(out, "Opt in locally (zero network) by running: qakit check --record  (or verify/audit --record)")
		return
	}

	if res.Exists && res.TotalRuns > 0 {
		fmt.Fprintf(out, "  Runs:       %d shown (of %d total) — %d passed, %d failed (%.1f%% pass rate)\n",
			res.WindowRuns, res.TotalRuns, res.PassedRuns, res.FailedRuns, res.PassRate)
	}
	if res.Waivers.Samples > 0 {
		fmt.Fprintf(out, "  Waivers:    %d -> %d (%+d across %d audit/check run(s))\n",
			res.Waivers.First, res.Waivers.Latest, res.Waivers.Delta, res.Waivers.Samples)
	}
	if len(res.TopFlakyGates) > 0 {
		fmt.Fprintf(out, "  Flaky:      %s\n", formatGateCounts(res.TopFlakyGates))
	}
	if len(res.TopFailedGates) > 0 {
		fmt.Fprintf(out, "  Failed:     %s\n", formatGateCounts(res.TopFailedGates))
	}
	if len(res.TopQuarantined) > 0 {
		fmt.Fprintf(out, "  Quarantine: %s\n", formatGateCounts(res.TopQuarantined))
	}
	if len(res.GateDurations) > 0 {
		fmt.Fprintln(out, "\nGate duration trends:")
		for _, d := range res.GateDurations {
			flag := ""
			if d.Regression {
				if plain {
					flag = " [REGRESSION]"
				} else {
					flag = " ⚠️ REGRESSION"
				}
			}
			fmt.Fprintf(out, "  %-16s p50=%dms  p95=%dms  latest=%dms (%+.1f%%, n=%d)%s\n",
				d.Gate, d.P50Ms, d.P95Ms, d.LatestMs, d.DriftPct, d.Samples, flag)
		}
	}
	if res.JUnit != nil {
		fmt.Fprintf(out, "\nJUnit diagnostics (%d file(s), %d case run(s), %d unique, %d flaky):\n",
			len(res.JUnit.Files), res.JUnit.TotalCases, res.JUnit.UniqueCases, len(res.JUnit.FlakyCases))
		for _, fc := range res.JUnit.FlakyCases {
			fmt.Fprintf(out, "  FLAKY  %s  (%d passed, %d failed, max %.3fs)\n",
				fc.ID, fc.Passes, fc.Failures, fc.MaxDurationSec)
		}
		if len(res.JUnit.SlowestCases) > 0 {
			limit := len(res.JUnit.SlowestCases)
			if limit > 5 {
				limit = 5
			}
			fmt.Fprintln(out, "  Slowest cases:")
			for _, sc := range res.JUnit.SlowestCases[:limit] {
				fmt.Fprintf(out, "    %.3fs max (avg %.3fs, n=%d)  %s\n",
					sc.MaxDurationSec, sc.AvgDurationSec, sc.Runs, sc.ID)
			}
		}
	}

	if res.Allure != nil {
		fmt.Fprintf(out, "\nAllure results: %d result file(s) written to %s — render HTML with `allure serve %s`\n",
			res.Allure.Results, res.Allure.Dir, res.Allure.Dir)
	}

	if res.Compare != nil {
		c := res.Compare
		fmt.Fprintf(out, "\nCompare (before: %d runs vs after: %d runs, window %d):\n", c.Before.Runs, c.After.Runs, c.Window)
		fmt.Fprintf(out, "  Pass rate:  %.1f%% -> %.1f%% (%+.1f pp)\n", c.Before.PassRate, c.After.PassRate, c.PassRateDelta)
		if len(c.NewFlaky) > 0 {
			fmt.Fprintf(out, "  New flaky:  %s\n", strings.Join(c.NewFlaky, ", "))
		}
		if len(c.NewFailures) > 0 {
			fmt.Fprintf(out, "  New failures: %s\n", strings.Join(c.NewFailures, ", "))
		}
		if c.Regressed {
			fmt.Fprintf(out, "  %sREGRESSION: pass rate dropped or new failures appeared\n", headerPrefix("⚠️", plain))
		}
	}

	if res.Pyramid != nil {
		fmt.Fprintf(out, "\nTest pyramid (%d file(s), %d test case(s)):\n", res.Pyramid.TotalFiles, res.Pyramid.TotalCases)
		for _, l := range res.Pyramid.Layers {
			fmt.Fprintf(out, "  %-6s %4d file(s)  %5d case(s)  (%5.1f%%)\n", l.Layer, l.Files, l.Cases, l.Pct)
		}
		if res.Pyramid.InvertedPyramid {
			fmt.Fprintf(out, "  %s%s\n", headerPrefix("⚠️", plain), res.Pyramid.Warning)
		}
	}

	if len(res.Recent) == 0 {
		return
	}
	fmt.Fprintln(out, "\nRecent runs:")
	for _, e := range res.Recent {
		status := "✅ pass"
		if plain {
			status = "PASS"
		}
		if !e.Passed {
			if plain {
				status = "FAIL"
			} else {
				status = "❌ fail"
			}
		}
		extra := ""
		if len(e.FlakyGates) > 0 {
			extra += " flaky=" + strings.Join(e.FlakyGates, ",")
		}
		if len(e.FailedGates) > 0 {
			extra += " failed=" + strings.Join(e.FailedGates, ",")
		}
		if len(e.QuarantinedGates) > 0 {
			extra += " quarantined=" + strings.Join(e.QuarantinedGates, ",")
		}
		if e.AuditFindings > 0 {
			extra += fmt.Sprintf(" findings=%d", e.AuditFindings)
		}
		if e.Waived > 0 {
			extra += fmt.Sprintf(" waived=%d", e.Waived)
		}
		fmt.Fprintf(out, "  %s  %-7s  %s%s\n", e.Timestamp, e.Command, status, extra)
	}
}

func formatGateCounts(items []engine.GateCount) string {
	parts := make([]string, 0, len(items))
	for _, it := range items {
		parts = append(parts, fmt.Sprintf("%s (%dx)", it.Gate, it.Count))
	}
	return strings.Join(parts, ", ")
}
