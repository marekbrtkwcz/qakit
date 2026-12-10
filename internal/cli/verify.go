package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newVerifyCmd(opts *globalOptions) *cobra.Command {
	var dir string

	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Run the preset's quality gates twice in a row (green twice) and report the result",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := engine.Verify(engine.VerifyOptions{Dir: dir})
			if err != nil {
				return err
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

			plain := isPlainMode(opts.plain)
			modulesPart := ""
			if len(res.Modules) > 0 {
				modulesPart = " modules=" + strings.Join(res.Modules, ",")
			}
			fmt.Fprintf(out, "%sqakit verify preset=%s%s rounds=%d dir=%s\n\n",
				headerPrefix("🏁", plain), res.Preset, modulesPart, res.Rounds, res.Dir)

			if res.Note != "" {
				fmt.Fprintf(out, "%s%s\n", headerPrefix("ℹ️", plain), res.Note)
			}
			if len(res.Gates) == 0 {
				// Nothing was executed: this must not read as a green run.
				fmt.Fprintf(out, "\n%sNo gates executed — nothing was verified.\n", headerPrefix("⚠️", plain))
				return nil
			}
			for _, g := range res.Gates {
				badge := "✅ pass"
				if plain {
					badge = "pass"
				}
				status := g.ExitCode
				if status != 0 {
					if plain {
						badge = "FAIL"
					} else {
						badge = "❌ FAIL"
					}
				}
				fmt.Fprintf(out, "  %-8s round=%d %-12s %-8s (%dms)\n", badge, g.Round, g.Gate, strings.Join(g.Command, " "), g.DurationMs)
			}

			if res.Passed {
				fmt.Fprintf(out, "\n%sAll gates green %d times in a row.\n", headerPrefix("✅", plain), res.Rounds)
				return nil
			}
			for _, g := range res.Gates {
				if g.ExitCode != 0 {
					fmt.Fprintf(out, "\n%s gate=%s round=%d exit=%d\n%s\n", headerPrefix("❌", plain), g.Gate, g.Round, g.ExitCode, g.Output)
				}
			}
			return exitError(ExitCodeVerifyFailed, fmt.Errorf("verify failed: %d gate run(s) did not pass (exit code %d)", res.Failed, ExitCodeVerifyFailed))
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")

	return cmd
}
