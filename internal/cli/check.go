package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newCheckCmd(opts *globalOptions) *cobra.Command {
	var (
		dir           string
		skipDoctor    bool
		skipStatus    bool
		skipAudit     bool
		skipTrace     bool
		skipVerify    bool
		enableTrace   bool
		traceStrict   bool
		failFast      bool
		ratchet       bool
		since         string
		gates         []string
		tags          []string
		shard         string
		junitPath     string
		excludes      []string
		rounds        int
		timeout       time.Duration
		sarifPath     string
		summaryPath   string
		prCommentPath string
		githubSummary bool
		record        bool
		recursive     bool
	)

	cmd := &cobra.Command{
		Use:   "check",
		Short: "🩺 Run doctor, status, audit, and verify in one pass with unified exit code, JSON, SARIF, and Markdown summary",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, stop := notifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			shardIndex, shardCount, err := parseShard(shard)
			if err != nil {
				return err
			}
			// The same selection rules `qakit verify` enforces: an explicit
			// gate list already narrows the run, and a partial run (any
			// selection flag) must not enter the trend history.
			if len(gates) > 0 && (shard != "" || since != "" || len(tags) > 0) {
				return fmt.Errorf("--gate cannot be combined with --shard, --since, or --tags (they already narrow the verify stage)")
			}
			if record && (since != "" || shard != "" || len(gates) > 0 || len(tags) > 0) {
				return fmt.Errorf("--record cannot be combined with --since, --shard, --gate, or --tags (a partial verify run must not enter the trend history)")
			}

			if recursive {
				return runCheckRecursive(cmd, opts, dir, skipDoctor, skipStatus, skipAudit, skipTrace, skipVerify, enableTrace, traceStrict, failFast, ratchet, since, gates, tags, shardIndex, shardCount, excludes, rounds, timeout, sarifPath, junitPath, ctx)
			}
			res, err := engine.Check(engine.CheckOptions{
				Dir:             dir,
				QakitVersion:    resolvedVersion(),
				SkipDoctor:      skipDoctor,
				SkipStatus:      skipStatus,
				SkipAudit:       skipAudit,
				SkipTrace:       skipTrace,
				SkipVerify:      skipVerify,
				Trace:           enableTrace,
				TraceStrict:     traceStrict,
				FailFast:        failFast,
				Ratchet:         ratchet,
				Since:           since,
				Gates:           gates,
				Tags:            tags,
				ShardIndex:      shardIndex,
				ShardCount:      shardCount,
				Exclude:         excludes,
				Rounds:          rounds,
				Timeout:         timeout,
				OverlayApprover: overlayApprover(cmd, opts, false),
				Context:         ctx,
			})
			if err != nil {
				return err
			}
			if engine.ShouldRecordHistory(dir, record) {
				if recErr := engine.RecordCheckHistory(dir, res); recErr != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: failed to record local history: %v\n", recErr)
				}
			}

			if sarifPath != "" {
				if err := writeReportFile(sarifPath, func(w io.Writer) error {
					return engine.WriteCheckSARIF(w, res, resolvedVersion())
				}); err != nil {
					return fmt.Errorf("write SARIF report: %w", err)
				}
			}

			if junitPath != "" {
				if res.Verify == nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: verify stage did not run, no JUnit report written\n")
				} else if err := writeReportFile(junitPath, func(w io.Writer) error {
					return engine.WriteJUnit(w, *res.Verify)
				}); err != nil {
					return fmt.Errorf("write JUnit report: %w", err)
				}
			}

			if summaryPath != "" {
				if err := writeReportFile(summaryPath, func(w io.Writer) error {
					return engine.WriteCheckMarkdown(w, res)
				}); err != nil {
					return fmt.Errorf("write Markdown summary: %w", err)
				}
			}
			if prCommentPath != "" {
				// Written after the history record so the trend delta compares
				// this run against the previous one (report --compare 1).
				if err := writeReportFile(prCommentPath, func(w io.Writer) error {
					return engine.WriteCheckPRComment(w, res, dir)
				}); err != nil {
					return fmt.Errorf("write PR comment: %w", err)
				}
			}
			if githubSummary {
				if ghPath := strings.TrimSpace(os.Getenv("GITHUB_STEP_SUMMARY")); ghPath != "" {
					var buf bytes.Buffer
					if err := engine.WriteCheckMarkdown(&buf, res); err != nil {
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

			out := cmd.OutOrStdout()
			if opts.json {
				if err := writeJSON(out, res); err != nil {
					return err
				}
				if !res.Passed {
					return exitError(res.ExitCode, fmt.Errorf("qakit check failed (exit code %d)", res.ExitCode))
				}
				return nil
			}

			plain := isPlainMode(opts.plain, out)
			fmt.Fprintf(out, "%sqakit check dir=%s\n\n", headerPrefix("🧪", plain), res.Dir)
			for _, st := range res.Stages {
				badge := checkStageBadge(st.Status, plain)
				fmt.Fprintf(out, "  %s %-8s %s\n", padRight(badge, 8), st.Name, st.Detail)
			}

			if !res.Passed {
				fmt.Fprintf(out, "\n%sCheck failed (exit code %d).\n", headerPrefix("❌", plain), res.ExitCode)
				return exitError(res.ExitCode, fmt.Errorf("qakit check failed (exit code %d)", res.ExitCode))
			}
			fmt.Fprintf(out, "\n%sAll checks passed.\n", headerPrefix("✅", plain))
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory")
	cmd.Flags().BoolVar(&skipDoctor, "skip-doctor", false, "Skip the doctor environment check")
	cmd.Flags().BoolVar(&skipStatus, "skip-status", false, "Skip the status drift check")
	cmd.Flags().BoolVar(&skipAudit, "skip-audit", false, "Skip the silent-skip / ratchet audit")
	cmd.Flags().BoolVar(&skipTrace, "skip-trace", false, "Skip the plan-to-test traceability check even if --trace/--trace-strict is set")
	cmd.Flags().BoolVar(&enableTrace, "trace", false, "Run the plan-to-test traceability stage (CP-*/NB-*/SD-* in docs/test-plans)")
	cmd.Flags().BoolVar(&traceStrict, "trace-strict", false, "Run the trace stage in strict mode (fail on uncovered NB-*/SD-* and orphaned IDs)")
	cmd.Flags().BoolVar(&skipVerify, "skip-verify", false, "Skip running verification gates")
	cmd.Flags().BoolVar(&failFast, "fail-fast", false, "Stop at the first failing stage or verification gate")
	cmd.Flags().BoolVar(&ratchet, "ratchet", false, "Enable --ratchet in the audit stage (block coverage/baseline/waiver regressions)")
	cmd.Flags().StringVar(&since, "since", "", "Git ref scoping two stages: the audit (and ratchet base) only looks at changes since it, and the verify stage runs only gates whose \"paths\" globs match those changes")
	cmd.Flags().StringArrayVar(&gates, "gate", nil, "Run only the named verify gate; repeatable (rejects unknown names)")
	cmd.Flags().StringSliceVar(&tags, "tags", nil, "Run only verify gates tagged with any of these labels plus all untagged gates (tags declared as \"tags\" in .qakit.json verify.gates; a tag matching no gate is an error)")
	cmd.Flags().StringVar(&shard, "shard", "", "Run only the i-th of n shards of the verify gate list (e.g. --shard 2/3); run all n shards as parallel CI jobs to cover the list")
	cmd.Flags().StringVar(&junitPath, "junit", "", "Write a JUnit XML report for the verify stage to this path")
	cmd.Flags().StringArrayVar(&excludes, "exclude", nil, "Additional paths/globs to exclude in the audit stage (repeatable)")
	cmd.Flags().IntVar(&rounds, "rounds", 0, "Verification rounds for the verify stage (default: 2)")
	cmd.Flags().DurationVar(&timeout, "timeout", 0, "Per-gate timeout for the verify stage (e.g. 2m)")
	cmd.Flags().StringVar(&sarifPath, "sarif", "", "Write a combined SARIF 2.1.0 report (audit + verify) to this path")
	cmd.Flags().StringVar(&summaryPath, "summary", "", "Write a GitHub-Flavored Markdown summary to this path")
	cmd.Flags().StringVar(&prCommentPath, "pr-comment", "", "Write one compact Markdown block for a PR comment (stages + trace orphans + flaky delta vs the previous run) to this path")
	cmd.Flags().BoolVar(&githubSummary, "github-summary", false, "Append the Markdown summary to $GITHUB_STEP_SUMMARY when set")
	cmd.Flags().BoolVar(&record, "record", false, "Append check metrics to local .qakit/history.jsonl (auto-enabled once the file exists; zero network)")
	cmd.Flags().BoolVar(&recursive, "recursive", false, "Run the full check pipeline in the monorepo root and every workspace from the root .qakit.json \"workspaces\" globs (or auto-discovered sub-repositories)")
	cmd.MarkFlagsMutuallyExclusive("recursive", "summary")
	cmd.MarkFlagsMutuallyExclusive("recursive", "pr-comment")
	cmd.MarkFlagsMutuallyExclusive("recursive", "github-summary")
	cmd.MarkFlagsMutuallyExclusive("recursive", "record")

	return cmd
}

func checkStageBadge(status string, plain bool) string {
	if plain {
		return "[" + strings.ToUpper(status) + "]"
	}
	switch status {
	case "pass":
		return "✅ PASS"
	case "fail":
		return "❌ FAIL"
	default:
		return "⏩ SKIP"
	}
}

func runCheckRecursive(cmd *cobra.Command, opts *globalOptions, dir string, skipDoctor, skipStatus, skipAudit, skipTrace, skipVerify, enableTrace, traceStrict, failFast, ratchet bool, since string, gates, tags []string, shardIndex, shardCount int, excludes []string, rounds int, timeout time.Duration, sarifPath, junitPath string, ctx context.Context) error {
	res, err := engine.CheckRecursive(engine.CheckOptions{
		Dir:             dir,
		QakitVersion:    resolvedVersion(),
		SkipDoctor:      skipDoctor,
		SkipStatus:      skipStatus,
		SkipAudit:       skipAudit,
		SkipTrace:       skipTrace,
		SkipVerify:      skipVerify,
		Trace:           enableTrace,
		TraceStrict:     traceStrict,
		FailFast:        failFast,
		Ratchet:         ratchet,
		Since:           since,
		Gates:           gates,
		Tags:            tags,
		ShardIndex:      shardIndex,
		ShardCount:      shardCount,
		Exclude:         excludes,
		Rounds:          rounds,
		Timeout:         timeout,
		OverlayApprover: overlayApprover(cmd, opts, false),
		Context:         ctx,
	})
	if err != nil {
		return err
	}

	if sarifPath != "" {
		if err := writeReportFile(sarifPath, func(w io.Writer) error {
			return engine.WriteCheckRecursiveSARIF(w, res, resolvedVersion())
		}); err != nil {
			return fmt.Errorf("write SARIF report %s: %w", sarifPath, err)
		}
	}
	if junitPath != "" {
		if err := writeReportFile(junitPath, func(w io.Writer) error {
			return engine.WriteCheckRecursiveJUnit(w, res)
		}); err != nil {
			return fmt.Errorf("write JUnit report %s: %w", junitPath, err)
		}
	}

	out := cmd.OutOrStdout()
	if opts.json {
		if err := writeJSON(out, res); err != nil {
			return err
		}
	} else {
		plain := isPlainMode(opts.plain, out)
		fmt.Fprintf(out, "%sqakit check --recursive root=%s workspaces=%d\n", headerPrefix("🧪", plain), res.Root, len(res.Workspaces))
		for _, w := range res.Workspaces {
			fmt.Fprintf(out, "\n== %s ==\n", w.Dir)
			if w.Err != "" {
				fmt.Fprintf(out, "  error: %s\n", w.Err)
				continue
			}
			for _, st := range w.Check.Stages {
				badge := checkStageBadge(st.Status, plain)
				fmt.Fprintf(out, "  %s %-8s %s\n", padRight(badge, 8), st.Name, st.Detail)
			}
		}
	}

	if !res.Passed() {
		code := res.ExitCode()
		return exitError(code, fmt.Errorf("qakit check --recursive failed (exit code %d)", code))
	}
	return nil
}
