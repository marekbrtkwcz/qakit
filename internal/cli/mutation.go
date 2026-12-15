package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newMutationCmd(opts *globalOptions) *cobra.Command {
	var (
		dir       string
		threshold float64
		command   string
		timeout   time.Duration
	)

	cmd := &cobra.Command{
		Use:   "mutation",
		Short: "🧬 Mutation testing commands",
	}

	run := &cobra.Command{
		Use:   "run",
		Short: "🧬 Run the mutation-testing tool for the active preset and gate on the score",
		Long: "Run the mutation runner the mutation module configures for the active preset\n" +
			"(stryker for vitest/web-e2e, mutmut for python-pytest, gremlins for go-api), parse the\n" +
			"mutation score (JSON report first, then the 'mutation score: N%' output line), and fail\n" +
			"with exit code 5 when the score is below --threshold. --command overrides the runner\n" +
			"(shell-split, e.g. \"npx stryker run --reporters clearText,json\"). An unparseable score is\n" +
			"an error, never a silent pass. Requires the mutation module: qakit add mutation.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := engine.MutationRun(engine.MutationOptions{
				Dir:       dir,
				Threshold: threshold,
				Command:   command,
				Timeout:   timeout,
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
				score := "n/a"
				if res.Score != nil {
					score = fmt.Sprintf("%.1f%%", *res.Score)
				}
				fmt.Fprintf(out, "%sqakit mutation run tool=%s preset=%s score=%s threshold=%.1f (%dms)\n",
					headerPrefix("🧬", plain), res.Tool, res.Preset, score, res.Threshold, res.DurationMs)
				if res.Passed {
					fmt.Fprintf(out, "%smutation score meets the threshold\n", headerPrefix("✅", plain))
				} else {
					fmt.Fprintf(out, "%smutation score %.1f%% below threshold %.1f%% — strengthen the assertions\n",
						headerPrefix("❌", plain), *res.Score, res.Threshold)
					return exitError(ExitCodeMutationLow, fmt.Errorf("mutation score %.1f%% below threshold %.1f%% (exit code %d)", *res.Score, res.Threshold, ExitCodeMutationLow))
				}
			}
			if !res.Passed {
				return exitError(ExitCodeMutationLow, fmt.Errorf("mutation score below threshold (exit code %d)", ExitCodeMutationLow))
			}
			return nil
		},
	}

	run.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	run.Flags().Float64Var(&threshold, "threshold", 0, "Minimum mutation score in percent (0-100); 0 disables the gate (report only); below it the command exits 5")
	run.Flags().StringVar(&command, "command", "", "Override the mutation runner command (shell-split), e.g. \"npx stryker run\"")
	run.Flags().DurationVar(&timeout, "timeout", 30*time.Minute, "Mutation run timeout (mutation testing is slow)")

	cmd.AddCommand(run)

	return cmd
}
