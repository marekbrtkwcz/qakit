package cli

import (
	"fmt"
	"io"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
)

func countMissingRequired(results []doctor.CheckResult) int {
	missingRequired := 0
	for _, r := range results {
		if !r.Satisfied() && !r.Tool.Optional {
			missingRequired++
		}
	}
	return missingRequired
}

func requiredToolsError(results []doctor.CheckResult, missingRequired int) error {
	for _, r := range results {
		if r.Found && !r.VersionOK && !r.Tool.Optional {
			return fmt.Errorf("%d required tool(s) missing or outdated", missingRequired)
		}
	}
	return fmt.Errorf("%d required tool(s) missing", missingRequired)
}

// doctorHintIndent aligns install/upgrade hints under the tool-name column.
var doctorHintIndent = strings.Repeat(" ", 2+doctorColumnWidth+1)

// writeDoctorReport renders the per-tool lines. A tool that is installed but
// too old must not show [OK]: the badge reflects Satisfied (found AND version
// ok), and an upgrade hint is printed instead.
func writeDoctorReport(out io.Writer, results []doctor.CheckResult, plain bool) {
	for _, r := range results {
		badge := doctorResultBadge(r.Found, r.VersionOK, r.Tool.Optional, plain)
		if r.Found {
			versionPart := ""
			if r.Version != "" {
				versionPart = fmt.Sprintf(" (%s)", r.Version)
			}
			fmt.Fprintf(out, "  %s %-13s (%s) -> %s%s\n", padRight(badge, doctorColumnWidth), r.Tool.Name, r.Tool.Category, r.ResolvedPath, versionPart)
			if !r.VersionOK {
				fmt.Fprintf(out, "%supgrade: %s\n", doctorHintIndent, r.InstallHint)
			}
			continue
		}
		fmt.Fprintf(out, "  %s %-13s (%s)\n", padRight(badge, doctorColumnWidth), r.Tool.Name, r.Tool.Category)
		fmt.Fprintf(out, "%sinstall: %s\n", doctorHintIndent, r.InstallHint)
	}
}

func newDoctorCmd(opts *globalOptions) *cobra.Command {
	var (
		checkCSV string
		dir      string
		fix      bool
	)

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check local runtimes and AI CLI binaries; --fix repairs common repo config issues",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var names []string
			if strings.TrimSpace(checkCSV) != "" {
				names = strings.Split(checkCSV, ",")
			}

			results, m, err := doctor.RunForDir(names, dir, runtime.GOOS, nil)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			missingRequired := countMissingRequired(results)

			var fixes []doctor.FixResult
			failedFixes := 0
			if fix {
				fixes = doctor.FixRepoIssues(dir, m)
				for _, f := range fixes {
					if !f.Applied {
						failedFixes++
					}
				}
			}
			// Compute warnings AFTER fixing so a repaired issue is not shown
			// as both a warning and a fix.
			warnings := doctor.RepoWarningsWithVersion(dir, m, resolvedVersion())

			if opts.json {
				payload := struct {
					OS              string               `json:"os"`
					Arch            string               `json:"arch"`
					Dir             string               `json:"dir,omitempty"`
					Preset          string               `json:"preset,omitempty"`
					Modules         []string             `json:"modules,omitempty"`
					MissingRequired int                  `json:"missingRequired"`
					Tools           []doctor.CheckResult `json:"tools"`
					Warnings        []string             `json:"warnings,omitempty"`
					Fixes           []doctor.FixResult   `json:"fixes,omitempty"`
				}{
					OS:              runtime.GOOS,
					Arch:            runtime.GOARCH,
					Dir:             dir,
					MissingRequired: missingRequired,
					Tools:           results,
					Warnings:        warnings,
					Fixes:           fixes,
				}
				if m != nil {
					payload.Preset = m.Preset
					payload.Modules = m.Modules
				}
				if err := writeJSON(out, payload); err != nil {
					return err
				}
				if missingRequired > 0 {
					return requiredToolsError(results, missingRequired)
				}
				if failedFixes > 0 {
					return fmt.Errorf("%d automatic fix(es) failed", failedFixes)
				}
				return nil
			}

			plain := isPlainMode(opts.plain, cmd.OutOrStdout())
			contextPart := ""
			if m != nil {
				contextPart = fmt.Sprintf(" preset=%s", m.Preset)
				if len(m.Modules) > 0 {
					contextPart += " modules=" + strings.Join(m.Modules, ",")
				}
			}
			fmt.Fprintf(out, "%sqakit doctor (%s/%s)%s\n\n", headerPrefix("🩺", plain), runtime.GOOS, runtime.GOARCH, contextPart)

			writeDoctorReport(out, results, plain)
			for _, w := range warnings {
				fmt.Fprintf(out, "\n%s%s\n", headerPrefix("⚠️", plain), w)
			}

			if fix {
				if len(fixes) == 0 {
					fmt.Fprintf(out, "\n%sNo automatic fixes needed.\n", headerPrefix("🔧", plain))
				}
				for _, f := range fixes {
					badge := "applied"
					if !f.Applied {
						badge = "FAILED"
					}
					fmt.Fprintf(out, "\n%s[%s] %s: %s\n", headerPrefix("🔧", plain), badge, f.Action, f.Detail)
				}
			}

			if missingRequired > 0 {
				return requiredToolsError(results, missingRequired)
			}
			if failedFixes > 0 {
				return fmt.Errorf("%d automatic fix(es) failed", failedFixes)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&checkCSV, "check", "", fmt.Sprintf("Comma-separated tools to check (%s)", strings.Join(doctor.ToolNames(), ",")))
	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory to inspect for .qakit.json preset requirements")
	cmd.Flags().BoolVar(&fix, "fix", false, "Automatically repair common repo config issues (git hooks path, AGENTS.md references in CLAUDE.md/GEMINI.md)")
	return cmd
}
