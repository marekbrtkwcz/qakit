package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newExplainCmd(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "explain [rule]",
		Short: "Explain a qakit audit rule: why it exists, how to fix it, and valid waiver/opt-in syntax",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			plain := isPlainMode(opts.plain, out)

			if len(args) == 0 {
				all := engine.ExplainAllAuditRules()
				if opts.json {
					return writeJSON(out, map[string]any{"rules": all})
				}
				fmt.Fprintf(out, "%sqakit audit rules (run 'qakit explain <rule>' for details):\n\n", headerPrefix("📖", plain))
				for _, exp := range all {
					fmt.Fprintf(out, "  %-22s %s\n", string(exp.Rule), exp.Summary)
				}
				return nil
			}

			exp, err := engine.ExplainAuditRule(args[0])
			if err != nil {
				return err
			}
			if opts.json {
				return writeJSON(out, exp)
			}

			fmt.Fprintf(out, "%s%s\n\n", headerPrefix("📖", plain), exp.Rule)
			fmt.Fprintf(out, "Summary: %s\n", exp.Summary)
			fmt.Fprintf(out, "Why:     %s\n", exp.Why)
			fmt.Fprintf(out, "Fix:     %s\n\n", exp.Fix)
			fmt.Fprintf(out, "Before (flagged):\n  %s\n\n", exp.BadExample)
			fmt.Fprintf(out, "After (clean):\n  %s\n", exp.GoodExample)
			if exp.WaiverExample != "" {
				fmt.Fprintf(out, "\nTemporary waiver:\n  %s\n", exp.WaiverExample)
			}
			if exp.OptInExample != "" {
				fmt.Fprintf(out, "\nConfig-gated opt-in:\n  %s\n", exp.OptInExample)
			}
			return nil
		},
	}
	return cmd
}
