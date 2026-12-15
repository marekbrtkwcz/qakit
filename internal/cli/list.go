package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newListCmd(opts *globalOptions) *cobra.Command {
	var verbose bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "📋 List available presets, attachable modules, and AI client adapters",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			plain := isPlainMode(opts.plain, cmd.OutOrStdout())

			if verbose {
				res, err := engine.ListVerbose()
				if err != nil {
					return err
				}
				if opts.json {
					return writeJSON(out, res)
				}
				printVerbose(out, res, plain)
				return nil
			}

			res, err := engine.List()
			if err != nil {
				return err
			}

			if opts.json {
				return writeJSON(out, res)
			}

			fmt.Fprintf(out, "%sPresets:\n", headerPrefix("📦", plain))
			for _, p := range res.Presets {
				fmt.Fprintf(out, "  %-14s %s\n", p.Name, p.Description)
			}

			fmt.Fprintf(out, "\n%sModules (qakit add <module>):\n", headerPrefix("🧩", plain))
			for _, m := range res.Modules {
				compat := "all presets"
				if len(m.Presets) > 0 {
					compat = strings.Join(m.Presets, ", ")
				}
				fmt.Fprintf(out, "  %-14s %s [%s]\n", m.Name, m.Description, compat)
			}

			fmt.Fprintf(out, "\n%sAdapters (--adapters):\n", headerPrefix("🔌", plain))
			for _, a := range res.Adapters {
				fmt.Fprintf(out, "  %-14s %s\n", a.Name, a.Description)
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show files, skills, and runtime requirements for each preset/module")
	return cmd
}

func printVerbose(out io.Writer, res engine.ListVerboseResult, plain bool) {
	w := func(format string, a ...any) {
		fmt.Fprintf(out, format, a...)
	}
	sep := " — "
	if plain {
		sep = " - "
	}

	w("%sPresets (verbose):\n", headerPrefix("📦", plain))
	for _, p := range res.Presets {
		w("  %s%s%s\n", p.Name, sep, p.Description)
		if len(p.Requires) > 0 {
			reqs := make([]string, 0, len(p.Requires))
			for _, r := range p.Requires {
				if v := p.MinVersions[r]; v != "" {
					r += " >=" + v
				}
				reqs = append(reqs, r)
			}
			w("    requires:  %s\n", strings.Join(reqs, ", "))
		}
		if len(p.Skills) > 0 {
			w("    skills:    %s\n", strings.Join(p.Skills, ", "))
		}
		if len(p.Files) > 0 {
			w("    files (%d):\n", len(p.Files))
			display := p.Files
			if len(display) > 20 {
				display = display[:20]
			}
			for _, f := range display {
				w("      %s\n", f)
			}
			if len(p.Files) > 20 {
				w("      ... and %d more files\n", len(p.Files)-20)
			}
		}
	}

	w("\n%sModules (verbose, qakit add <module>):\n", headerPrefix("🧩", plain))
	for _, m := range res.Modules {
		compat := "all presets"
		if len(m.Presets) > 0 {
			compat = strings.Join(m.Presets, ", ")
		}
		w("  %s%s%s [%s]\n", m.Name, sep, m.Description, compat)
		if len(m.Skills) > 0 {
			w("    skills:               %s\n", strings.Join(m.Skills, ", "))
		}
		if len(m.Agents) > 0 {
			w("    agents:               %s\n", strings.Join(m.Agents, ", "))
		}
		if len(m.ManagedFiles) > 0 {
			w("    managed files (%d):   %s\n", len(m.ManagedFiles), truncateList(m.ManagedFiles, 5))
		}
		if len(m.UnmanagedFiles) > 0 {
			w("    unmanaged files (%d): %s\n", len(m.UnmanagedFiles), truncateList(m.UnmanagedFiles, 5))
		}
	}

	w("\n%sAdapters (--adapters):\n", headerPrefix("🔌", plain))
	for _, a := range res.Adapters {
		w("  %-14s %s\n", a.Name, a.Description)
	}
}

func truncateList(items []string, max int) string {
	if len(items) <= max {
		return strings.Join(items, ", ")
	}
	return strings.Join(items[:max], ", ") + fmt.Sprintf(", ... (+%d more)", len(items)-max)
}
