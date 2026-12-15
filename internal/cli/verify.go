package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

// notifyContext wires OS cancellation signals (Ctrl-C/SIGTERM) into a context;
// a package-level variable so tests can substitute a manual cancel.
var notifyContext = signal.NotifyContext

func newVerifyCmd(opts *globalOptions) *cobra.Command {
	var (
		dir        string
		failFast   bool
		lastFailed bool
		gates      []string
		tags       []string
		rounds     int
		timeout    time.Duration
		junitPath  string
		sarifPath  string
		record     bool
		recursive  bool
		shard      string
		since      string
		changed    string
	)

	cmd := &cobra.Command{
		Use:   "verify",
		Short: "✅ Run the preset's quality gates twice in a row (green twice) and report the result",
		Long: "Run the preset's quality gates twice in a row (\"green twice\") and report every run.\n\n" +
			"Progress streams to stderr while the gates execute; the result table goes to stdout\n" +
			"(and --json to stdout only). Use --gate to run a single gate while debugging,\n" +
			"--fail-fast to stop at the first failure, and --junit/--sarif to write CI reports.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			plain := isPlainMode(opts.plain, cmd.OutOrStdout())

			// `--since` is the canonical name (audit and check use it for the
			// same base-revision concept); `--changed` is the accepted alias.
			changedBase := since
			if changed != "" {
				if changedBase != "" {
					return fmt.Errorf("--since and --changed are aliases: pass only one")
				}
				changedBase = changed
			}

			shardIndex, shardCount, err := parseShard(shard)
			if err != nil {
				return err
			}
			if lastFailed {
				if len(gates) > 0 || shard != "" || changedBase != "" || len(tags) > 0 || recursive || record {
					return fmt.Errorf("--last-failed cannot be combined with --gate, --shard, --since/--changed, --tags, --recursive, or --record")
				}
				failedGates, lfErr := engine.LastFailedGates(dir)
				if lfErr != nil {
					return lfErr
				}
				gates = failedGates
			}
			// Selection shrinks what a run proves, so the flags that narrow a
			// run explicitly or record trends refuse to combine with it.
			if len(gates) > 0 && (shard != "" || changedBase != "" || len(tags) > 0) {
				return fmt.Errorf("--gate cannot be combined with --shard, --since/--changed, or --tags (they already narrow the run)")
			}
			if record && (shard != "" || changedBase != "" || len(tags) > 0) {
				return fmt.Errorf("--record cannot be combined with --shard, --since/--changed, or --tags (a partial run must not enter the trend history)")
			}

			if recursive {
				return runVerifyRecursive(cmd, opts, dir, gates, tags, rounds, timeout, failFast, shardIndex, shardCount, changedBase, junitPath, sarifPath)
			}

			// Live progress is stderr-only: stdout stays a clean result table (or
			// pure JSON), so piping verify into jq never sees a half-written gate.
			var hooks engine.VerifyHooks
			streamed := !opts.json
			if streamed {
				progress := cmd.ErrOrStderr()
				errPlain := isPlainMode(opts.plain, progress)
				hooks = engine.VerifyHooks{
					OnStart: func(gate engine.GateCommand, round int) {
						fmt.Fprintf(progress, "  %s round=%d %-12s %s\n",
							padRight(progressBadge(gateBadgeRunning, errPlain), gateColumnWidth), round, gate.Name, strings.Join(gate.Command, " "))
					},
					OnOutput: func(gate string, round int, line string) {
						fmt.Fprintf(progress, "  %s %s\n", progressGutter(errPlain), line)
					},
					OnFinish: func(run engine.GateRun) {
						fmt.Fprintf(progress, "  %s round=%d %-12s %-8s (%dms)\n",
							padRight(progressBadge(gateBadgeOf(run), errPlain), gateColumnWidth), run.Round, run.Gate,
							strings.Join(run.Command, " "), run.DurationMs)
					},
				}
			}

			// Ctrl-C/SIGTERM cancels the run through the engine's Context: the
			// running gate's process tree is killed and the result reports
			// cancelled instead of a stale pass.
			ctx, stop := notifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			res, err := engine.Verify(engine.VerifyOptions{
				Dir:         dir,
				Gates:       gates,
				Tags:        tags,
				ShardIndex:  shardIndex,
				ShardCount:  shardCount,
				ChangedBase: changedBase,
				FailFast:    failFast,
				Rounds:      rounds,
				Timeout:     timeout,
				Context:     ctx,
				Hooks:       hooks,
			})
			if err != nil {
				return err
			}

			// Write reports before rendering the result: a failing run must still
			// leave an artifact for CI (JUnit for the test reporter, SARIF for
			// code scanning).
			if err := writeVerifyReports(res, junitPath, sarifPath); err != nil {
				return err
			}
			if !res.Cancelled && len(res.Gates) > 0 && !lastFailed && len(gates) == 0 && shard == "" && changedBase == "" && len(tags) == 0 && engine.ShouldRecordHistory(dir, record) {
				if recErr := engine.RecordVerifyHistory(dir, res); recErr != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: failed to record local history: %v\n", recErr)
				}
			}

			if res.Cancelled {
				out := cmd.OutOrStdout()
				if opts.json {
					if err := writeJSON(out, res); err != nil {
						return err
					}
				} else {
					fmt.Fprintf(out, "%s%s\n", headerPrefix("🛑", plain), res.Note)
					if len(res.Gates) > 0 {
						printVerifyReportPaths(out, plain, junitPath, sarifPath)
					}
				}
				return exitError(ExitCodeVerifyCancelled, fmt.Errorf("verify cancelled (exit code %d)", ExitCodeVerifyCancelled))
			}

			out := cmd.OutOrStdout()
			if opts.json {
				if err := writeJSON(out, res); err != nil {
					return err
				}
				// Exit 4 only when gates actually ran and failed; a preset
				// without gates reports passed:false + note but exits 0.
				if !res.Passed && len(res.Gates) > 0 {
					return exitError(ExitCodeVerifyFailed, fmt.Errorf("verify failed: %d gate run(s) did not pass (exit code %d)", res.Failed, ExitCodeVerifyFailed))
				}
				return nil
			}

			modulesPart := ""
			if len(res.Modules) > 0 {
				modulesPart = " modules=" + strings.Join(res.Modules, ",")
			}
			scopePart := ""
			if len(gates) > 0 {
				scopePart = " gates=" + strings.Join(res.ConfiguredGates, ",")
			}
			ffPart := ""
			if res.FailFast {
				ffPart = " fail-fast"
			}
			shardPart := ""
			if res.Shard != "" {
				shardPart = " shard=" + res.Shard
			}
			tagsPart := ""
			if len(res.Tags) > 0 {
				tagsPart = " tags=" + strings.Join(res.Tags, ",")
			}
			fmt.Fprintf(out, "%sqakit verify preset=%s%s%s%s%s%s rounds=%d dir=%s\n\n",
				headerPrefix("🏁", plain), res.Preset, modulesPart, scopePart, ffPart, shardPart, tagsPart, res.Rounds, res.Dir)

			if res.Note != "" {
				fmt.Fprintf(out, "%s%s\n", headerPrefix("ℹ️", plain), res.Note)
			}
			if len(res.Gates) == 0 {
				// Nothing was executed: this must not read as a green run.
				sep := "—"
				if plain {
					sep = "-"
				}
				fmt.Fprintf(out, "\n%sNo gates executed %s nothing was verified.\n", headerPrefix("⚠️", plain), sep)
				if junitPath != "" || sarifPath != "" {
					fmt.Fprintf(out, "%sno gates executed %s no report written\n", headerPrefix("⚠️", plain), sep)
				}
				return nil
			}
			for _, g := range res.Gates {
				badge := "✅ pass"
				if plain {
					badge = "pass"
				}
				status := g.ExitCode
				if status != 0 {
					switch {
					case g.Quarantined && plain:
						badge = "QUAR"
					case g.Quarantined:
						badge = "⚠️ QUAR"
					case plain:
						badge = "FAIL"
					default:
						badge = "❌ FAIL"
					}
				}
				fmt.Fprintf(out, "  %s round=%d %-12s %-8s (%dms)\n", padRight(badge, gateColumnWidth), g.Round, g.Gate, strings.Join(g.Command, " "), g.DurationMs)
			}

			if len(res.QuarantinedGates) > 0 {
				fmt.Fprintf(out, "\n%sQuarantined (non-blocking): %s (active entries in .qakit.quarantine.json).\n",
					headerPrefix("⚠️", plain), strings.Join(res.QuarantinedGates, ", "))
			}
			if len(res.ExpiredQuarantine) > 0 {
				fmt.Fprintf(out, "\n%sExpired quarantine: %s — stabilize or remove expired entries in .qakit.quarantine.json.\n",
					headerPrefix("❌", plain), strings.Join(res.ExpiredQuarantine, ", "))
			}

			if res.Passed {
				if res.Rounds == 1 {
					fmt.Fprintf(out, "\n%sAll gates green (1 round; re-run with --rounds 2 for the green-twice gate).\n", headerPrefix("✅", plain))
				} else {
					fmt.Fprintf(out, "\n%sAll gates green %d times in a row.\n", headerPrefix("✅", plain), res.Rounds)
				}
				printVerifyReportPaths(out, plain, junitPath, sarifPath)
				return nil
			}
			if res.Aborted {
				// Fail-fast: later gates and rounds never ran, so say so instead
				// of implying the remaining gates passed.
				fmt.Fprintf(out, "\n%sStopped after the first failure (--fail-fast): later gates and rounds did not run.\n",
					headerPrefix("🛑", plain))
			}
			if len(res.FlakyGates) > 0 {
				fmt.Fprintf(out, "\n%sFlaky: %s passed in one round and failed in another with no edits in between.\n"+
					"  Stabilize the test (timing, ordering, shared state, randomness) instead of changing product logic.\n",
					headerPrefix("🎲", plain), strings.Join(res.FlakyGates, ", "))
			}
			for _, g := range res.Gates {
				if g.ExitCode != 0 && !g.Quarantined {
					fmt.Fprintf(out, "\n%sgate=%s round=%d exit=%d\n", headerPrefix("❌", plain), g.Gate, g.Round, g.ExitCode)
					// The output already scrolled past on stderr; repeating a
					// multi-thousand-line log here would bury the summary.
					fmt.Fprintf(out, "  output streamed live on stderr above (%dms)\n", g.DurationMs)
				}
			}
			printVerifyReportPaths(out, plain, junitPath, sarifPath)
			if res.Failed == 0 && len(res.ExpiredQuarantine) > 0 {
				return exitError(ExitCodeVerifyFailed, fmt.Errorf("verify failed: %d expired quarantine entry(ies) in .qakit.quarantine.json (exit code %d)", len(res.ExpiredQuarantine), ExitCodeVerifyFailed))
			}
			return exitError(ExitCodeVerifyFailed, fmt.Errorf("verify failed: %d gate run(s) did not pass (exit code %d)", res.Failed, ExitCodeVerifyFailed))
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	cmd.Flags().StringVar(&shard, "shard", "", "Run only the i-th of n shards of the gate list (e.g. --shard 2/3): every gate runs on exactly one shard, so CI runs all n shards as parallel jobs")
	cmd.Flags().StringVar(&since, "since", "", "Run only gates whose \"paths\" globs match files changed relative to the given git revision (e.g. origin/main or HEAD~1); gates without \"paths\" always run; with --recursive, a workspace runs only when it (or a manifest it extends) owns a changed file")
	cmd.Flags().StringVar(&changed, "changed", "", "Alias for --since")
	cmd.Flags().BoolVar(&failFast, "fail-fast", false, "Stop after the first failing gate run (skips later gates and the second round)")
	cmd.Flags().BoolVar(&lastFailed, "last-failed", false, "Re-run only gates that failed or flaked in the latest recorded verify/check run from .qakit/history.jsonl")
	cmd.Flags().StringArrayVar(&gates, "gate", nil, "Run only the named gate; repeatable (rejects unknown names)")
	cmd.Flags().StringSliceVar(&tags, "tags", nil, "Run only gates tagged with any of these labels plus all untagged gates (e.g. --tags smoke,regression; tags are declared per gate as \"tags\" in .qakit.json verify.gates; a tag matching no gate is an error)")
	cmd.Flags().IntVar(&rounds, "rounds", 0, "Number of consecutive rounds to run (default 2 for 'green twice')")
	cmd.Flags().DurationVar(&timeout, "timeout", 0, "Per-gate timeout (Go duration, e.g. 5m; overrides QAKIT_VERIFY_TIMEOUT)")
	cmd.Flags().StringVar(&junitPath, "junit", "", "Write a JUnit XML report to this path")
	cmd.Flags().StringVar(&sarifPath, "sarif", "", "Write a SARIF 2.1.0 report to this path")
	cmd.Flags().BoolVar(&record, "record", false, "Append run metrics to local .qakit/history.jsonl (auto-enabled once the file exists; zero network)")
	cmd.Flags().BoolVar(&recursive, "recursive", false, "Run gates in the monorepo root and every workspace from the root .qakit.json \"workspaces\" globs (or auto-discovered sub-repositories)")
	cmd.MarkFlagsMutuallyExclusive("recursive", "record")

	return cmd
}

// parseShard splits an "i/n" shard flag into its numbers (empty is off).
func parseShard(shard string) (index, count int, err error) {
	if shard == "" {
		return 0, 0, nil
	}
	parts := strings.Split(shard, "/")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("--shard expects i/n such as 2/3, got %q", shard)
	}
	index, errIdx := strconv.Atoi(strings.TrimSpace(parts[0]))
	count, errCnt := strconv.Atoi(strings.TrimSpace(parts[1]))
	if errIdx != nil || errCnt != nil {
		return 0, 0, fmt.Errorf("--shard expects i/n such as 2/3, got %q", shard)
	}
	return index, count, nil
}

func runVerifyRecursive(cmd *cobra.Command, opts *globalOptions, dir string, gates, tags []string, rounds int, timeout time.Duration, failFast bool, shardIndex, shardCount int, changedBase string, junitPath, sarifPath string) error {
	plain := isPlainMode(opts.plain, cmd.OutOrStdout())
	ctx, stop := notifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var hooks engine.VerifyHooks
	if !opts.json {
		progress := cmd.ErrOrStderr()
		errPlain := isPlainMode(opts.plain, progress)
		hooks = engine.VerifyHooks{
			OnStart: func(gate engine.GateCommand, round int) {
				fmt.Fprintf(progress, "  %s round=%d %-12s %s\n",
					padRight(progressBadge(gateBadgeRunning, errPlain), gateColumnWidth), round, gate.Name, strings.Join(gate.Command, " "))
			},
			OnOutput: func(gate string, round int, line string) {
				fmt.Fprintf(progress, "  %s %s\n", progressGutter(errPlain), line)
			},
			OnFinish: func(run engine.GateRun) {
				fmt.Fprintf(progress, "  %s round=%d %-12s %-8s (%dms)\n",
					padRight(progressBadge(gateBadgeOf(run), errPlain), gateColumnWidth), run.Round, run.Gate,
					strings.Join(run.Command, " "), run.DurationMs)
			},
		}
	}

	res, err := engine.VerifyRecursive(engine.VerifyOptions{
		Dir:         dir,
		Gates:       gates,
		Tags:        tags,
		ShardIndex:  shardIndex,
		ShardCount:  shardCount,
		ChangedBase: changedBase,
		FailFast:    failFast,
		Rounds:      rounds,
		Timeout:     timeout,
		Context:     ctx,
		Hooks:       hooks,
	})
	if err != nil {
		return err
	}

	if junitPath != "" {
		if err := writeReportFile(junitPath, func(w io.Writer) error {
			return engine.WriteVerifyRecursiveJUnit(w, res)
		}); err != nil {
			return fmt.Errorf("write JUnit report %s: %w", junitPath, err)
		}
	}
	if sarifPath != "" {
		if err := writeReportFile(sarifPath, func(w io.Writer) error {
			return engine.WriteVerifyRecursiveSARIF(w, res, resolvedVersion())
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
		fmt.Fprintf(out, "%sqakit verify --recursive root=%s workspaces=%d\n", headerPrefix("🏁", plain), res.Root, len(res.Workspaces))
		for _, w := range res.Workspaces {
			fmt.Fprintf(out, "\n== %s ==\n", w.Dir)
			if w.Err != "" {
				fmt.Fprintf(out, "  error: %s\n", w.Err)
				continue
			}
			if w.Verify.Skipped {
				fmt.Fprintf(out, "  -> skipped: %s\n", w.Verify.Note)
				continue
			}
			for _, g := range w.Verify.Gates {
				badge := "✅ pass"
				if plain {
					badge = "pass"
				}
				if g.ExitCode != 0 {
					if g.Quarantined {
						if plain {
							badge = "QUAR"
						} else {
							badge = "⚠️ QUAR"
						}
					} else if plain {
						badge = "FAIL"
					} else {
						badge = "❌ FAIL"
					}
				}
				fmt.Fprintf(out, "  %s round=%d %-12s %-8s (%dms)\n", padRight(badge, gateColumnWidth), g.Round, g.Gate, strings.Join(g.Command, " "), g.DurationMs)
			}
			fmt.Fprintf(out, "  -> passed=%t failed=%d rounds=%d\n", w.Verify.Passed, w.Verify.Failed, w.Verify.Rounds)
			if w.Verify.Rounds == 0 && w.Verify.Note != "" {
				fmt.Fprintf(out, "  -> nothing verified: %s\n", w.Verify.Note)
			}
		}
	}

	if !res.Passed() {
		failed := 0
		for _, w := range res.Workspaces {
			failed += w.Verify.Failed
			if w.Err != "" {
				failed++
			}
		}
		return exitError(ExitCodeVerifyFailed, fmt.Errorf("verify failed across workspaces: %d failing gate run(s) or error(s) (exit code %d)", failed, ExitCodeVerifyFailed))
	}
	return nil
}

// gateBadge values rendered by the live progress stream.
const (
	gateBadgeRunning = "run"
	gateBadgePassed  = "pass"
	gateBadgeFailed  = "FAIL"
)

func gateBadgeOf(run engine.GateRun) string {
	if run.ExitCode != 0 {
		return gateBadgeFailed
	}
	return gateBadgePassed
}

// progressBadge renders a progress badge; plain mode is ASCII only.
func progressBadge(badge string, plain bool) string {
	if plain {
		return badge
	}
	switch badge {
	case gateBadgeRunning:
		return "▸"
	case gateBadgeFailed:
		return "❌ FAIL"
	default:
		return "✅ pass"
	}
}

func progressGutter(plain bool) string {
	if plain {
		return "   |"
	}
	return "   │"
}

// writeVerifyReports renders the requested reports. Files are only written when
// gates actually ran, so an empty ai-overlay verify cannot leave a report that
// reads as a green test suite.
func writeVerifyReports(res engine.VerifyResult, junitPath, sarifPath string) error {
	if junitPath == "" && sarifPath == "" {
		return nil
	}
	if len(res.Gates) == 0 {
		return nil
	}
	if junitPath != "" {
		if err := writeReportFile(junitPath, func(w io.Writer) error {
			return engine.WriteJUnit(w, res)
		}); err != nil {
			return fmt.Errorf("write JUnit report %s: %w", junitPath, err)
		}
	}
	if sarifPath != "" {
		if err := writeReportFile(sarifPath, func(w io.Writer) error {
			return engine.WriteSARIF(w, res, resolvedVersion())
		}); err != nil {
			return fmt.Errorf("write SARIF report %s: %w", sarifPath, err)
		}
	}
	return nil
}

// writeReportFile renders into memory first, then writes the file, so a render
// error can never leave a truncated report behind.
func writeReportFile(path string, render func(io.Writer) error) error {
	var buf bytes.Buffer
	if err := render(&buf); err != nil {
		return err
	}
	if parent := filepath.Dir(path); parent != "" && parent != "." {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func printVerifyReportPaths(out io.Writer, plain bool, junitPath, sarifPath string) {
	if junitPath != "" {
		fmt.Fprintf(out, "%swrote JUnit report: %s\n", headerPrefix("🧾", plain), junitPath)
	}
	if sarifPath != "" {
		fmt.Fprintf(out, "%swrote SARIF report: %s\n", headerPrefix("🧾", plain), sarifPath)
	}
}
