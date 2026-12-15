package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newAuditCmd(opts *globalOptions) *cobra.Command {
	var (
		dir            string
		excludes       []string
		sarifPath      string
		baselinePath   string
		noBaseline     bool
		writeBaseline  bool
		pruneBaseline  bool
		since          string
		ratchet        bool
		expiringWithin string
		record         bool
		recursive      bool
		explain        bool
		pruneExpired   bool
		dryRun         bool
	)

	cmd := &cobra.Command{
		Use:   "audit",
		Short: "🔍 Scan for silent test skips, lint/type suppressions, and expired waivers",
		Long: "Scans source/test files and GitHub Actions workflows for undocumented skips\n" +
			"(test.skip, t.Skip, @pytest.mark.skip/xfail, pytest.importorskip, continue-on-error: true,\n" +
			"//nolint, eslint-disable, biome-ignore, @ts-expect-error, # noqa, # ruff: noqa,\n" +
			"# pylint: disable, # type: ignore, # pyright: ignore, # mypy: ignore-errors).\n" +
			"Temporary suppressions require an adjacent comment:\n" +
			"  qakit-waiver: owner=@alice expires=YYYY-MM-DD reason=\"why\"\n" +
			"A skip gated on configuration (the test runs once env vars are set) takes:\n" +
			"  qakit-optin: env=API_BASE_URL,API_TOKEN reason=\"why\"\n" +
			"which is accepted only on a skip whose file reads every named variable.\n" +
			"Exits with code 2 when any unwaived, invalid, or expired finding is present.\n\n" +
			"Adopting on a legacy repository: `qakit audit --write-baseline` accepts the\n" +
			"current findings as debt (" + engine.AuditBaselineFileName + "); later audits\n" +
			"fail only on NEW findings. Fixed entries are reported so the baseline shrinks.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			expiringDays, err := parseExpiringWithinDays(expiringWithin)
			if err != nil {
				return err
			}
			if pruneExpired {
				pres, err := engine.PruneExpiredWaivers(dir, excludes, dryRun)
				if err != nil {
					return fmt.Errorf("prune expired waivers: %w", err)
				}
				out := cmd.OutOrStdout()
				if opts.json {
					return writeJSON(out, pres)
				}
				plain := isPlainMode(opts.plain, out)
				mode := "Pruned"
				suffix := ""
				if dryRun {
					mode = "Would prune"
					suffix = " [dry-run]"
				}
				fmt.Fprintf(out, "%s%s %d expired waiver comment(s) in %d file(s) (scanned %d)%s\n",
					headerPrefix("🧹", plain), mode, pres.Pruned, len(pres.FilesChanged), pres.ScannedFiles, suffix)
				for _, f := range pres.FilesChanged {
					fmt.Fprintf(out, "  %s\n", f)
				}
				if pres.Inline > 0 {
					fmt.Fprintf(out, "%d expired waiver(s) trail on code lines and were left untouched — remove them by hand.\n", pres.Inline)
				}
				return nil
			}
			if recursive {
				return runAuditRecursive(cmd, opts, dir, excludes, since, ratchet, expiringDays, sarifPath, explain)
			}
			res, err := engine.Audit(engine.AuditOptions{
				Dir:                dir,
				Exclude:            excludes,
				BaselinePath:       baselinePath,
				IgnoreBaseline:     noBaseline || writeBaseline,
				Since:              since,
				Ratchet:            ratchet,
				ExpiringWithinDays: expiringDays,
			})
			if err != nil {
				return err
			}

			if writeBaseline {
				path, n, err := engine.WriteAuditBaseline(dir, baselinePath, res)
				if err != nil {
					return fmt.Errorf("write audit baseline: %w", err)
				}
				out := cmd.OutOrStdout()
				if opts.json {
					return writeJSON(out, map[string]any{"baseline": path, "accepted": n, "waived": res.Waived})
				}
				plain := isPlainMode(opts.plain, out)
				fmt.Fprintf(out, "%sWrote audit baseline %s: %d existing finding(s) accepted as debt.\n", headerPrefix("📌", plain), path, n)
				fmt.Fprintln(out, "Commit it; from now on `qakit audit` fails only on NEW skips/suppressions. Review changes to this file like code.")
				return nil
			}

			if pruneBaseline {
				path, remaining, pruned, err := engine.PruneAuditBaseline(dir, baselinePath, res)
				if err != nil {
					return fmt.Errorf("prune audit baseline: %w", err)
				}
				out := cmd.OutOrStdout()
				if opts.json {
					if err := writeJSON(out, map[string]any{
						"baseline":  path,
						"pruned":    pruned,
						"remaining": remaining,
						"passed":    res.Passed,
						"findings":  res.Findings,
					}); err != nil {
						return err
					}
				} else {
					plain := isPlainMode(opts.plain, out)
					fmt.Fprintf(out, "%sPruned audit baseline %s: removed %d stale entr(ies), %d remaining.\n",
						headerPrefix("🧹", plain), path, pruned, remaining)
					if !res.Passed {
						fmt.Fprintf(out, "%s%d new finding(s) remain unbaselined and were NOT added to the baseline:\n\n",
							headerPrefix("❌", plain), len(res.Findings))
						printAuditFindings(out, res.Findings, plain, explain)
					}
				}
				if !res.Passed {
					return exitError(ExitCodeDrift, fmt.Errorf("audit failed: %d finding(s) (%d unwaived, %d invalid, %d expired; exit code %d)",
						len(res.Findings), res.Unwaived, res.Invalid, res.Expired, ExitCodeDrift))
				}
				return nil
			}

			// The report is written before the exit code is decided: a CI job
			// uploads it precisely when the audit fails.
			if sarifPath != "" {
				if err := writeReportFile(sarifPath, func(w io.Writer) error {
					return engine.WriteAuditSARIF(w, res, resolvedVersion())
				}); err != nil {
					return fmt.Errorf("write SARIF report: %w", err)
				}
			}
			if engine.ShouldRecordHistory(dir, record) {
				if recErr := engine.RecordAuditHistory(dir, res); recErr != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: failed to record local history: %v\n", recErr)
				}
			}

			out := cmd.OutOrStdout()
			if opts.json {
				if err := writeJSON(out, res); err != nil {
					return err
				}
				if !res.Passed {
					return exitError(ExitCodeDrift, fmt.Errorf("audit failed: %d finding(s) (%d unwaived, %d invalid, %d expired; exit code %d)",
						len(res.Findings), res.Unwaived, res.Invalid, res.Expired, ExitCodeDrift))
				}
				return nil
			}

			plain := isPlainMode(opts.plain, cmd.OutOrStdout())
			sinceNote := ""
			if since != "" {
				sinceNote = fmt.Sprintf(" since=%s", since)
			}
			fmt.Fprintf(out, "%sqakit audit dir=%s scanned=%d%s\n\n", headerPrefix("🔎", plain), res.Dir, res.ScannedFiles, sinceNote)

			printAuditFindings(out, res.Findings, plain, explain)

			if len(res.Findings) > 0 {
				fmt.Fprintln(out)
			}
			fmt.Fprintf(out, "Summary: %d unwaived, %d invalid-waiver, %d expired-waiver, %d active-waiver(s), %d opt-in(s)\n",
				res.Unwaived, res.Invalid, res.Expired, res.Waived, res.OptedIn)
			if len(res.DisabledRules) > 0 {
				fmt.Fprintf(out, "Disabled rules (via .qakit.json): %s\n", strings.Join(res.DisabledRules, ", "))
			}
			if res.Baseline != "" {
				fmt.Fprintf(out, "Baseline: %d known finding(s) accepted by %s\n", res.Baselined, res.Baseline)
				if res.StaleBaseline > 0 {
					fmt.Fprintf(out, "%s%d baseline entr(ies) no longer match (fixed): re-run with --prune-baseline to shrink it.\n", headerPrefix("🧹", plain), res.StaleBaseline)
				}
			}
			if len(res.ExpiringWaivers) > 0 {
				fmt.Fprintf(out, "\n%sExpiring soon (within %dd, non-blocking): %d waiver(s)\n",
					headerPrefix("⏳", plain), expiringDays, len(res.ExpiringWaivers))
				for _, w := range res.ExpiringWaivers {
					owner, expires := "", ""
					if w.Waiver != nil {
						owner, expires = w.Waiver.Owner, w.Waiver.Expires
					}
					fmt.Fprintf(out, "  %s:%d  expires=%s  owner=%s  (%s)\n", w.Path, w.Line, expires, owner, w.Rule)
				}
			}

			if !res.Passed {
				hint := "Add an adjacent comment: qakit-waiver: owner=@name expires=YYYY-MM-DD reason=\"why\"\n" +
					"   A skip that only runs when configured: qakit-optin: env=VAR_NAME reason=\"why\" (VAR_NAME must be read in the file)"
				fmt.Fprintf(out, "\n%s%s\n", headerPrefix("💡", plain), hint)
				return exitError(ExitCodeDrift, fmt.Errorf("audit failed: %d finding(s) (%d unwaived, %d invalid, %d expired; exit code %d)",
					len(res.Findings), res.Unwaived, res.Invalid, res.Expired, ExitCodeDrift))
			}

			fmt.Fprintf(out, "\n%sClean: no silent skips or expired waivers.\n", headerPrefix("✅", plain))
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory to scan")
	cmd.Flags().StringArrayVar(&excludes, "exclude", nil, "Relative path, directory name, or glob to exclude (repeatable)")
	cmd.Flags().StringVar(&baselinePath, "baseline", "", "Audit baseline file (default: <dir>/"+engine.AuditBaselineFileName+" when it exists)")
	cmd.Flags().BoolVar(&noBaseline, "no-baseline", false, "Ignore the baseline and report every finding")
	cmd.Flags().BoolVar(&writeBaseline, "write-baseline", false, "Accept all current findings as existing debt: write the baseline and exit 0")
	cmd.Flags().BoolVar(&pruneBaseline, "prune-baseline", false, "Remove paid-off stale entries from the existing baseline without accepting new findings")
	cmd.MarkFlagsMutuallyExclusive("no-baseline", "write-baseline", "prune-baseline")
	cmd.Flags().StringVar(&sarifPath, "sarif", "", "Write a SARIF 2.1.0 report (findings + active waivers) to this path for code scanning")
	cmd.Flags().StringVar(&since, "since", "", "Only report findings on lines changed since this git ref (e.g. HEAD~3, branch, or commit SHA)")
	cmd.Flags().BoolVar(&ratchet, "ratchet", false, "Fail if coverage thresholds (fail_under / coverageThreshold), baseline debt, or active waivers regressed vs HEAD (or --since)")
	cmd.Flags().StringVar(&expiringWithin, "expiring-within", "", "Warn (non-blocking) about active waivers expiring within this window, e.g. 14d or 14")
	cmd.Flags().BoolVar(&record, "record", false, "Append audit metrics to local .qakit/history.jsonl (auto-enabled once the file exists; zero network)")
	cmd.Flags().BoolVar(&explain, "explain", false, "Print a one-line fix instruction next to each finding (same guidance as `qakit explain <rule>`)")
	cmd.Flags().BoolVar(&recursive, "recursive", false, "Scan the monorepo root and every workspace from the root .qakit.json \"workspaces\" globs (or auto-discovered sub-repositories)")
	cmd.Flags().BoolVar(&pruneExpired, "prune-expired", false, "Remove expired qakit-waiver: comments from source files (standalone comment lines only) instead of scanning; see --dry-run")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "With --prune-expired: report what would be removed without writing")
	cmd.MarkFlagsMutuallyExclusive("since", "write-baseline", "prune-baseline")
	cmd.MarkFlagsMutuallyExclusive("sarif", "write-baseline", "prune-baseline")
	cmd.MarkFlagsMutuallyExclusive("recursive", "write-baseline", "prune-baseline")
	// --prune-expired is a standalone mutating mode: pairwise exclusions (a
	// single group would also forbid legitimate combos like --recursive --sarif).
	for _, other := range []string{"no-baseline", "write-baseline", "prune-baseline", "since", "sarif", "ratchet", "record", "recursive", "baseline", "expiring-within", "explain"} {
		cmd.MarkFlagsMutuallyExclusive("prune-expired", other)
	}
	return cmd
}

func runAuditRecursive(cmd *cobra.Command, opts *globalOptions, dir string, excludes []string, since string, ratchet bool, expiringDays int, sarifPath string, explain bool) error {
	res, err := engine.AuditRecursive(engine.AuditOptions{
		Dir:                dir,
		Exclude:            excludes,
		Since:              since,
		Ratchet:            ratchet,
		ExpiringWithinDays: expiringDays,
	})
	if err != nil {
		return err
	}

	if sarifPath != "" {
		if err := writeReportFile(sarifPath, func(w io.Writer) error {
			return engine.WriteAuditRecursiveSARIF(w, res, resolvedVersion())
		}); err != nil {
			return fmt.Errorf("write SARIF report %s: %w", sarifPath, err)
		}
	}

	out := cmd.OutOrStdout()
	if opts.json {
		if err := writeJSON(out, res); err != nil {
			return err
		}
	} else {
		plain := isPlainMode(opts.plain, out)
		fmt.Fprintf(out, "%sqakit audit --recursive root=%s workspaces=%d\n", headerPrefix("🔎", plain), res.Root, len(res.Workspaces))
		for _, w := range res.Workspaces {
			fmt.Fprintf(out, "\n== %s ==\n", w.Dir)
			if w.Err != "" {
				fmt.Fprintf(out, "  error: %s\n", w.Err)
				continue
			}
			fmt.Fprintf(out, "scanned=%d\n", w.Audit.ScannedFiles)
			printAuditFindings(out, w.Audit.Findings, plain, explain)
			fmt.Fprintf(out, "Summary: %d unwaived, %d invalid-waiver, %d expired-waiver, %d active-waiver(s), %d opt-in(s)\n",
				w.Audit.Unwaived, w.Audit.Invalid, w.Audit.Expired, w.Audit.Waived, w.Audit.OptedIn)
		}
	}

	if !res.Passed() {
		total := 0
		for _, w := range res.Workspaces {
			total += w.Audit.Unwaived + w.Audit.Invalid + w.Audit.Expired
			if w.Err != "" {
				total++
			}
		}
		return exitError(ExitCodeDrift, fmt.Errorf("audit failed across workspaces: %d unwaived/invalid/expired finding(s) or error(s)", total))
	}
	return nil
}

func printAuditFindings(out io.Writer, findings []engine.AuditFinding, plain, explain bool) {
	for _, f := range findings {
		badge := auditStatusBadge(f.Status, plain)
		fmt.Fprintf(out, "  %s %-22s %s:%d\n", padRight(badge, auditColumnWidth), string(f.Rule), f.Path, f.Line)
		fmt.Fprintf(out, "      %s\n", f.Snippet)
		if f.Waiver != nil && f.Waiver.Error != "" {
			fmt.Fprintf(out, "      waiver: %s\n", f.Waiver.Error)
		}
		if explain {
			if exp, err := engine.ExplainAuditRule(string(f.Rule)); err == nil && exp.Fix != "" {
				fmt.Fprintf(out, "      fix: %s\n", exp.Fix)
			}
		}
	}
}

func auditStatusBadge(status engine.AuditStatus, plain bool) string {
	if plain {
		return strings.ToUpper(string(status))
	}
	switch status {
	case engine.AuditStatusExpiredWaiver:
		return "⏰ expired-waiver"
	case engine.AuditStatusInvalidWaiver:
		return "🚫 invalid-waiver"
	default:
		return "❌ unwaived"
	}
}

func parseExpiringWithinDays(raw string) (int, error) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return 0, nil
	}
	s = strings.TrimSuffix(s, "d")
	days, err := strconv.Atoi(s)
	if err != nil || days <= 0 {
		return 0, fmt.Errorf("invalid --expiring-within %q: expected a positive number of days (e.g. 14d or 14)", raw)
	}
	return days, nil
}
