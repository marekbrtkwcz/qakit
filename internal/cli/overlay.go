package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newOverlayCmd(opts *globalOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "overlay",
		Short: "🧩 Inspect and update the external team overlay pin (.qakit.overlay.lock)",
	}
	cmd.AddCommand(newOverlayInitCmd(opts))
	cmd.AddCommand(newOverlayStatusCmd(opts))
	cmd.AddCommand(newOverlayUpdateCmd(opts))
	return cmd
}

func newOverlayInitCmd(opts *globalOptions) *cobra.Command {
	var (
		dryRun bool
		force  bool
	)

	cmd := &cobra.Command{
		Use:   "init <dir>",
		Short: "✨ Scaffold a ready-to-use team overlay repository (skills/, agents/, files/, managed/, CI)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := engine.OverlayInit(engine.OverlayInitOptions{
				Dir:    args[0],
				DryRun: dryRun,
				Force:  force,
			})
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if opts.json {
				return writeJSON(out, res)
			}

			plain := isPlainMode(opts.plain, out)
			mode := "created"
			icon := "🧩"
			if res.DryRun {
				mode = "dry-run (no files written)"
				icon = "🔍"
			}
			fmt.Fprintf(out, "%sqakit overlay init [%s] dir=%s\n\n", headerPrefix(icon, plain), mode, res.Dir)
			printFileResults(out, res.Files, plain)
			if !res.DryRun {
				fmt.Fprintf(out, "\n%sNext: customize skills/agents/files/managed and attach via 'qakit init --overlay %s'.\n",
					headerPrefix("💡", plain), res.Dir)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview overlay skeleton files without writing to disk")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite existing files in the target overlay directory")
	return cmd
}

func newOverlayStatusCmd(opts *globalOptions) *cobra.Command {
	var (
		dir   string
		check bool
	)

	cmd := &cobra.Command{
		Use:   "status",
		Short: "🔍 Inspect the pinned overlay commit (read-only); pass --check to query upstream",
		Long: "Shows the configured overlay source, pinned commit in .qakit.overlay.lock, and local cache state.\n" +
			"Without --check, this command stays 100% offline. With --check, it queries the remote repository\n" +
			"via read-only 'git ls-remote' and exits with code 2 when upstream has a newer commit.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := engine.OverlayStatus(engine.OverlayStatusOptions{
				Dir:             dir,
				Check:           check,
				OverlayApprover: overlayApprover(cmd, opts, false),
			})
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if opts.json {
				if err := writeJSON(out, res); err != nil {
					return err
				}
				if res.Checked && res.Outdated {
					return exitError(ExitCodeDrift, fmt.Errorf("overlay %s is outdated (pinned %s, upstream %s; exit code %d); run 'qakit overlay update' to advance the pin", res.Source, shortSHA(res.PinnedCommit), shortSHA(res.UpstreamCommit), ExitCodeDrift))
				}
				return nil
			}

			plain := isPlainMode(opts.plain, cmd.OutOrStdout())
			if res.Local {
				fmt.Fprintf(out, "%soverlay %s (local directory; no commit pin)\n", headerPrefix("📁", plain), res.Source)
				return nil
			}

			fmt.Fprintf(out, "%soverlay %s\n", headerPrefix("🔒", plain), res.Source)
			fmt.Fprintf(out, "  pinned:   %s\n", shortSHA(res.PinnedCommit))
			if res.ResolvedAt != "" {
				fmt.Fprintf(out, "  lockedAt: %s\n", res.ResolvedAt)
			}
			cacheState := "cold (cache miss)"
			if res.CachePresent {
				cacheState = "warm (offline ready)"
			}
			fmt.Fprintf(out, "  cache:    %s\n", cacheState)

			if res.Checked {
				if res.Outdated {
					sep := "—"
					if plain {
						sep = "-"
					}
					fmt.Fprintf(out, "  upstream: %s (outdated %s run 'qakit overlay update')\n", shortSHA(res.UpstreamCommit), sep)
					return exitError(ExitCodeDrift, fmt.Errorf("overlay %s is outdated (pinned %s, upstream %s; exit code %d); run 'qakit overlay update' to advance the pin", res.Source, shortSHA(res.PinnedCommit), shortSHA(res.UpstreamCommit), ExitCodeDrift))
				}
				fmt.Fprintf(out, "  upstream: %s (up to date)\n", shortSHA(res.UpstreamCommit))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	cmd.Flags().BoolVar(&check, "check", false, "Query the remote Git repository via read-only ls-remote to detect newer commits")
	return cmd
}

func newOverlayUpdateCmd(opts *globalOptions) *cobra.Command {
	var (
		dir    string
		dryRun bool
		force  bool
	)

	cmd := &cobra.Command{
		Use:   "update",
		Short: "🔄 Fetch the latest overlay commit, refresh .qakit.overlay.lock, and re-sync managed files",
		Long: "Moves the overlay pin to the current upstream commit and re-applies the overlay.\n" +
			"Status, diff, sync, and the git hooks stay on the locked commit and work offline;\n" +
			"only this explicit command moves the pin.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := engine.OverlayUpdate(engine.OverlayUpdateOptions{
				Dir:             dir,
				DryRun:          dryRun,
				Force:           force,
				QakitVersion:    resolvedVersion(),
				OverlayApprover: overlayApprover(cmd, opts, false),
			})
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if opts.json {
				if err := writeJSON(out, res); err != nil {
					return err
				}
				if res.Conflicts > 0 {
					return exitError(ExitCodeConflicts, fmt.Errorf("overlay update skipped %d managed file(s) with conflicts (exit code %d); re-run with --force to overwrite them", res.Conflicts, ExitCodeConflicts))
				}
				return nil
			}

			plain := isPlainMode(opts.plain, cmd.OutOrStdout())
			drySuffix := ""
			if res.DryRun {
				drySuffix = " (dry-run)"
			}
			switch {
			case res.Local:
				sep := "—"
				if plain {
					sep = "-"
				}
				fmt.Fprintf(out, "%soverlay %s is a local directory; no commit to pin %s re-applied current content%s\n", headerPrefix("📁", plain), res.Source, sep, drySuffix)
			case res.Changed:
				fmt.Fprintf(out, "%soverlay %s: pin moved %s -> %s%s\n", headerPrefix("🔒", plain), res.Source, shortSHA(res.PreviousCommit), shortSHA(res.Commit), drySuffix)
			default:
				fmt.Fprintf(out, "%soverlay %s already pinned to %s (up to date)%s\n", headerPrefix("🔒", plain), res.Source, shortSHA(res.Commit), drySuffix)
			}
			if !res.Local {
				fmt.Fprintf(out, "  lockfile: .qakit.overlay.lock\n")
			}

			printFileResults(out, res.Files, plain)
			printWarnings(out, res.Warnings, plain, true)

			if res.Conflicts > 0 {
				fmt.Fprintf(out, "\n%s%d managed file(s) had local edits or already existed and were skipped. Re-run with --force to overwrite managed files.\n", headerPrefix("⚠️", plain), res.Conflicts)
				return exitError(ExitCodeConflicts, fmt.Errorf("overlay update skipped %d managed file(s) with conflicts (exit code %d); re-run with --force to overwrite them", res.Conflicts, ExitCodeConflicts))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview overlay update and file changes without writing to disk")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite locally modified managed files (never overwrites AGENTS.md)")
	return cmd
}

// shortSHA renders the first 12 characters of a commit SHA (or the input when
// it is not a SHA, e.g. an empty previous pin).
func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	if sha == "" {
		return "none"
	}
	return sha
}
