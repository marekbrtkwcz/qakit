package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newAuditCmd(opts *globalOptions) *cobra.Command {
	var (
		dir      string
		excludes []string
	)

	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Scan for silent test skips, lint/type suppressions, and expired waivers",
		Long: "Scans source/test files and GitHub Actions workflows for undocumented skips\n" +
			"(test.skip, t.Skip, @pytest.mark.skip, continue-on-error: true, //nolint,\n" +
			"eslint-disable, biome-ignore, @ts-expect-error, # noqa, # type: ignore).\n" +
			"Temporary suppressions require an adjacent comment:\n" +
			"  qakit-waiver: owner=@alice expires=YYYY-MM-DD reason=\"why\"\n" +
			"Exits with code 2 when any unwaived, invalid, or expired finding is present.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := engine.Audit(engine.AuditOptions{
				Dir:     dir,
				Exclude: excludes,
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
					return exitError(ExitCodeDrift, fmt.Errorf("audit failed: %d finding(s) (%d unwaived, %d invalid, %d expired; exit code %d)",
						len(res.Findings), res.Unwaived, res.Invalid, res.Expired, ExitCodeDrift))
				}
				return nil
			}

			plain := isPlainMode(opts.plain)
			fmt.Fprintf(out, "%sqakit audit dir=%s scanned=%d\n\n", headerPrefix("🔎", plain), res.Dir, res.ScannedFiles)

			for _, f := range res.Findings {
				badge := auditStatusBadge(f.Status, plain)
				fmt.Fprintf(out, "  %s %-22s %s:%d\n", padRight(badge, auditColumnWidth), string(f.Rule), f.Path, f.Line)
				fmt.Fprintf(out, "      %s\n", f.Snippet)
				if f.Waiver != nil && f.Waiver.Error != "" {
					fmt.Fprintf(out, "      waiver: %s\n", f.Waiver.Error)
				}
			}

			if len(res.Findings) > 0 {
				fmt.Fprintln(out)
			}
			fmt.Fprintf(out, "Summary: %d unwaived, %d invalid-waiver, %d expired-waiver, %d active-waiver(s)\n",
				res.Unwaived, res.Invalid, res.Expired, res.Waived)

			if !res.Passed {
				hint := "Add an adjacent comment: qakit-waiver: owner=@name expires=YYYY-MM-DD reason=\"why\""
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
	return cmd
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
