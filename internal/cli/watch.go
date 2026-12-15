package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newWatchCmd(opts *globalOptions) *cobra.Command {
	var (
		dir      string
		since    string
		tags     []string
		gates    []string
		rounds   int
		timeout  time.Duration
		interval time.Duration
		debounce time.Duration
		maxRuns  int
	)

	cmd := &cobra.Command{
		Use:   "watch",
		Short: "👀 Re-run the affected verification gates whenever files change (local dev loop)",
		Long: "Runs the verify stage once, then polls the repository and re-runs it whenever files\n" +
			"change relative to --since (default HEAD). The run uses the same --since selection as\n" +
			"`qakit verify --since`: only gates whose \"paths\" globs match changed files run, so a\n" +
			"change re-runs exactly the affected tests. Bursts of saves are debounced into one run;\n" +
			"Ctrl-C stops the loop. Polling (no external watcher) keeps qakit zero-dependency.\n\n" +
			"--gate/--tags narrow the run like in verify. --max-runs 1 runs once and exits (CI smoke).\n" +
			"Watch never records into the trend history (partial runs must not pollute it).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			plain := isPlainMode(opts.plain, cmd.OutOrStdout())
			ctx, stop := notifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			out := cmd.OutOrStdout()
			progress := cmd.ErrOrStderr()
			errPlain := isPlainMode(opts.plain, progress)
			var hooks engine.VerifyHooks
			if !opts.json {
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
			onRun := func(wr engine.WatchRun) {
				if opts.json {
					_ = writeJSON(out, wr)
					return
				}
				fmt.Fprintf(out, "\n%srun %d — %d changed file(s) vs %s; %d gate(s) ran, %d skipped\n",
					headerPrefix("👀", plain), wr.Run, len(wr.Changed), sinceOrHead(since), len(wr.Result.Gates), len(wr.Result.SkippedGates))
				for _, c := range wr.Changed {
					fmt.Fprintf(out, "  ~ %s\n", c)
				}
				if wr.Result.Passed {
					fmt.Fprintf(out, "  %sall %d gate run(s) green\n", headerPrefix("✅", plain), len(wr.Result.Gates))
				} else {
					fmt.Fprintf(out, "  %s%d gate run(s) failed\n", headerPrefix("❌", plain), wr.Result.Failed)
				}
			}

			err := engine.Watch(engine.WatchOptions{
				Dir:      dir,
				Base:     since,
				Interval: interval,
				Debounce: debounce,
				Rounds:   rounds,
				Gates:    gates,
				Tags:     tags,
				Timeout:  timeout,
				MaxRuns:  maxRuns,
				Context:  ctx,
				Hooks:    hooks,
				OnRun:    onRun,
			})
			if err != nil {
				return err
			}
			if !opts.json {
				fmt.Fprintf(out, "\n%sstopped\n", headerPrefix("🛑", plain))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	cmd.Flags().StringVar(&since, "since", "HEAD", "Git revision changes are measured against (the verify stage runs with --since <rev>)")
	cmd.Flags().StringSliceVar(&tags, "tags", nil, "Narrow runs to gates tagged with any of these labels plus all untagged gates (like verify --tags)")
	cmd.Flags().StringArrayVar(&gates, "gate", nil, "Run only the named gate; repeatable (rejects unknown names)")
	cmd.Flags().IntVar(&rounds, "rounds", 1, "Verification rounds per run (default 1: watch is a fast feedback loop)")
	cmd.Flags().DurationVar(&timeout, "timeout", 0, "Per-gate timeout (Go duration, e.g. 2m; overrides QAKIT_VERIFY_TIMEOUT)")
	cmd.Flags().DurationVar(&interval, "interval", time.Second, "Polling interval for file changes")
	cmd.Flags().DurationVar(&debounce, "debounce", 300*time.Millisecond, "Quiet window after the first change before a run starts (bursts become one run)")
	cmd.Flags().IntVar(&maxRuns, "max-runs", 0, "Stop after N runs (0 = run until Ctrl-C; 1 = run once and exit, useful for CI smoke)")

	return cmd
}

func sinceOrHead(since string) string {
	if strings.TrimSpace(since) == "" {
		return "HEAD"
	}
	return since
}
