package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/engine/verify"
)

func newQuarantineCmd(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "quarantine",
		Short: "🚧 Manage the time-bounded flaky-gate quarantine (.qakit.quarantine.json)",
		Long: "Manage " + verify.QuarantineFileName + ", the list of known-flaky verify gates whose\n" +
			"failures stop blocking the build until their expiry date.\n\n" +
			"An entry never hides a gate: quarantined gates still run on every `qakit verify`\n" +
			"and their failures are reported, only non-blocking until `expires` passes. After\n" +
			"that the entry itself fails the run until it is removed or the gate is stabilized.\n\n" +
			"Entries are capped at " + fmt.Sprint(verify.MaxQuarantineDays) + " days ahead, and the mutating\n" +
			"subcommands refuse to run without a terminal unless `--yes` is passed: quarantine\n" +
			"changes which quality gates can block a build. The command is deliberately not\n" +
			"exposed over MCP, so an AI agent cannot silence a gate on its own.",
	}
	cmd.AddCommand(
		newQuarantineListCmd(opts),
		newQuarantineAddCmd(opts),
		newQuarantineRemoveCmd(opts),
		newQuarantinePruneCmd(opts),
	)
	return cmd
}

func newQuarantineListCmd(opts *globalOptions) *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "📋 Show quarantined gates with their expiry and remaining days",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			res, err := engine.QuarantineList(engine.QuarantineListOptions{Dir: dir})
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if opts.json {
				return writeJSON(out, res)
			}
			writeQuarantineEntries(out, res, isPlainMode(opts.plain, out))
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing "+verify.QuarantineFileName)
	return cmd
}

func newQuarantineAddCmd(opts *globalOptions) *cobra.Command {
	var (
		dir     string
		gate    string
		owner   string
		expires string
		reason  string
	)
	cmd := &cobra.Command{
		Use:   "add",
		Short: "➕ Quarantine one known-flaky gate until an explicit expiry date",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireHumanConfirmation(cmd, opts, "quarantining a gate"); err != nil {
				return err
			}
			res, err := engine.QuarantineAdd(engine.QuarantineAddOptions{
				Dir:     dir,
				Gate:    gate,
				Owner:   owner,
				Expires: expires,
				Reason:  reason,
			})
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if opts.json {
				return writeJSON(out, res)
			}
			plain := isPlainMode(opts.plain, out)
			added := quarantineEntryFor(res, gate)
			fmt.Fprintf(out, "%sQuarantined gate=%s expires=%s (%s) owner=%s\n",
				headerPrefix("🧷", plain), added.Gate, added.Expires, daysLeftLabel(added), added.Owner)
			fmt.Fprintf(out, "    reason: %s\n", added.Reason)
			fmt.Fprintf(out, "    wrote %s (%d entr%s)\n", res.Path, len(res.Entries), plural(len(res.Entries), "y", "ies"))
			printWarnings(out, res.Warnings, plain, false)
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory")
	cmd.Flags().StringVar(&gate, "gate", "", "Verify gate to quarantine (e.g. tests, lint, smoke)")
	cmd.Flags().StringVar(&owner, "owner", "", "Who will stabilize the gate (e.g. @team-handle or an email)")
	cmd.Flags().StringVar(&expires, "expires", "", fmt.Sprintf("Expiry date (YYYY-MM-DD, at most %d days ahead)", verify.MaxQuarantineDays))
	cmd.Flags().StringVar(&reason, "reason", "", "Why the gate is known-flaky (printed by 'qakit quarantine list')")
	return cmd
}

func newQuarantineRemoveCmd(opts *globalOptions) *cobra.Command {
	var (
		dir  string
		gate string
	)
	cmd := &cobra.Command{
		Use:   "remove",
		Short: "🔓 Release a quarantined gate so its failures block the build again",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireHumanConfirmation(cmd, opts, "releasing a quarantined gate"); err != nil {
				return err
			}
			res, err := engine.QuarantineRemove(engine.QuarantineRemoveOptions{Dir: dir, Gate: gate})
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if opts.json {
				return writeJSON(out, res)
			}
			plain := isPlainMode(opts.plain, out)
			fmt.Fprintf(out, "%sReleased gate=%s\n", headerPrefix("✅", plain), gate)
			writeQuarantineFileOutcome(out, res)
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory")
	cmd.Flags().StringVar(&gate, "gate", "", "Quarantined gate to release")
	return cmd
}

func newQuarantinePruneCmd(opts *globalOptions) *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "prune",
		Short: "🧹 Drop every expired quarantine entry",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireHumanConfirmation(cmd, opts, "pruning expired quarantine entries"); err != nil {
				return err
			}
			res, err := engine.QuarantinePrune(engine.QuarantinePruneOptions{Dir: dir})
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if opts.json {
				return writeJSON(out, res)
			}
			plain := isPlainMode(opts.plain, out)
			if len(res.Dropped) == 0 {
				fmt.Fprintf(out, "%sNothing to prune: %d entr%s, none expired.\n",
					headerPrefix("🧷", plain), len(res.Entries), plural(len(res.Entries), "y", "ies"))
				return nil
			}
			fmt.Fprintf(out, "%sDropped %d expired entr%s: %s\n",
				headerPrefix("🧷", plain), len(res.Dropped), plural(len(res.Dropped), "y", "ies"), strings.Join(res.Dropped, ", "))
			writeQuarantineFileOutcome(out, res)
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory")
	return cmd
}

// requireHumanConfirmation refuses a mutation that changes which gates can block
// a build when stdin is not a terminal and --yes was not passed. Quarantine is
// CLI-only and the hooks module blocks agent file-edit tools from touching the
// file; this check closes the remaining path of an agent shelling out to qakit.
func requireHumanConfirmation(cmd *cobra.Command, opts *globalOptions, action string) error {
	if opts.yes {
		return nil
	}
	if f, ok := cmd.InOrStdin().(*os.File); ok && isTerminal(f) {
		return nil
	}
	return exitError(1, fmt.Errorf("%s changes which quality gates can block a build: run it in a terminal, or pass --yes if you really mean it (CI scripts)", action))
}

func writeQuarantineEntries(out io.Writer, res engine.QuarantineResult, plain bool) {
	fmt.Fprintf(out, "%sqakit quarantine dir=%s file=%s entries=%d max=%d days\n",
		headerPrefix("🧷", plain), res.Dir, quarantineFileLabel(res), len(res.Entries), res.MaxDays)
	if len(res.Entries) == 0 {
		fmt.Fprintf(out, "\n  no quarantined gates: every failure blocks the build\n")
		return
	}
	fmt.Fprintf(out, "\n  %s %s %s %s\n", padRight("GATE", 16), padRight("EXPIRES", 12), padRight("STATUS", 18), "OWNER / REASON")
	for _, e := range res.Entries {
		fmt.Fprintf(out, "  %s %s %s %s / %s\n",
			padRight(e.Gate, 16), padRight(e.Expires, 12), padRight(quarantineStatus(e, plain), 18), e.Owner, e.Reason)
	}
	printWarnings(out, res.Warnings, plain, false)
}

func quarantineStatus(e engine.QuarantineEntryInfo, plain bool) string {
	if e.Expired {
		if plain {
			return "EXPIRED"
		}
		return "⏰ expired"
	}
	return daysLeftLabel(e)
}

func daysLeftLabel(e engine.QuarantineEntryInfo) string {
	switch e.DaysLeft {
	case 0:
		return "expires today"
	case 1:
		return "1 day left"
	default:
		return fmt.Sprintf("%d days left", e.DaysLeft)
	}
}

func quarantineFileLabel(res engine.QuarantineResult) string {
	if res.Path == "" {
		return "(none)"
	}
	return res.Path
}

func writeQuarantineFileOutcome(out io.Writer, res engine.QuarantineResult) {
	if res.FileRemoved {
		fmt.Fprintf(out, "    %s removed: no entries left\n", verify.QuarantineFileName)
		return
	}
	fmt.Fprintf(out, "    %s now holds %d entr%s\n", res.Path, len(res.Entries), plural(len(res.Entries), "y", "ies"))
}

func quarantineEntryFor(res engine.QuarantineResult, gate string) engine.QuarantineEntryInfo {
	for _, e := range res.Entries {
		if e.Gate == strings.TrimSpace(gate) {
			return e
		}
	}
	return engine.QuarantineEntryInfo{Gate: strings.TrimSpace(gate)}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
