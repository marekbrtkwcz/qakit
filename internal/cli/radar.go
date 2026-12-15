package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
	"github.com/marekbrtkwcz/qakit/internal/toolradar"
)

const radarColumnWidth = 13

// newRadarClient is injectable so CLI tests can point radar at an httptest server.
var newRadarClient = func(timeout time.Duration, token string, fetchNotes bool) *toolradar.Client {
	return toolradar.NewClient(timeout, token, fetchNotes)
}

func newRadarCmd(opts *globalOptions) *cobra.Command {
	var (
		dir          string
		presetsMode  bool
		only         string
		outdatedOnly bool
		notes        bool
		security     bool
		markdown     bool
		timeout      time.Duration
	)

	cmd := &cobra.Command{
		Use:   "radar",
		Short: "📡 Scan QA tools and dependencies for newer upstream releases",
		Long: "Inspects QA dependencies and runtimes against upstream registries (npm, PyPI, GitHub Releases)\n" +
			"and highlights available major/minor/patch upgrades with release links and optional release notes.\n\n" +
			"In a user project, scans package.json, pyproject.toml, and runtimes matching .qakit.json.\n" +
			"In the qakit repository (or with --presets), scans all templates under assets/presets/.\n\n" +
			"Note: unlike offline commands (status, doctor, upgrade), `qakit radar` explicitly queries\n" +
			"upstream registries only when invoked.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if timeout <= 0 {
				return fmt.Errorf("--timeout must be positive (got %s)", timeout)
			}
			if opts.json && markdown {
				return fmt.Errorf("--json and --markdown cannot be combined")
			}
			targetDir := strings.TrimSpace(dir)
			if targetDir == "" {
				targetDir = "."
			}

			usePresets := presetsMode
			if !usePresets && shouldAutoUsePresets(targetDir) {
				usePresets = true
			}

			var (
				targets []toolradar.Target
				err     error
			)
			if usePresets {
				targets, err = toolradar.DiscoverTargets(targetDir)
			} else {
				targets, err = toolradar.DiscoverProjectTargets(targetDir)
			}
			if err != nil {
				return err
			}

			targets = toolradar.FilterTargets(targets, only)
			if len(targets) == 0 {
				if strings.TrimSpace(only) != "" {
					return fmt.Errorf("no tools matched filter %q in %s", only, targetDir)
				}
				return fmt.Errorf("no tracked QA tools or manifests (package.json, pyproject.toml, .qakit.json) found in %s", targetDir)
			}

			token := os.Getenv("GITHUB_TOKEN")
			if token == "" {
				token = os.Getenv("GH_TOKEN")
			}

			client := newRadarClient(timeout, token, notes)
			client.CheckSecurity = security
			ctx, cancel := context.WithTimeout(cmd.Context(), timeout*4)
			defer cancel()

			report := client.CheckAll(ctx, targets)
			report.SchemaDrifts = toolradar.DetectBiomeSchemaDrifts(targetDir, usePresets)
			report.Summary.SchemaDrifts = len(report.SchemaDrifts)
			report.RuntimeDrifts = toolradar.DetectRuntimeMinVersionDrifts(targetDir, usePresets, doctor.MinVersions())
			report.Summary.RuntimeDrifts = len(report.RuntimeDrifts)
			out := cmd.OutOrStdout()

			if opts.json {
				return writeJSON(out, report)
			}
			if markdown {
				_, err := io.WriteString(out, toolradar.FormatMarkdown(report, outdatedOnly))
				return err
			}

			plain := isPlainMode(opts.plain, out)
			renderRadarTable(out, report, targetDir, usePresets, outdatedOnly, plain)
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target project or qakit repository directory")
	cmd.Flags().BoolVar(&presetsMode, "presets", false, "Scan all embedded preset templates under assets/presets/ (qakit maintainer mode)")
	cmd.Flags().StringVar(&only, "only", "", "Comma-separated filter by tool name, preset, or ecosystem (e.g. web-e2e,k6,python)")
	cmd.Flags().BoolVar(&outdatedOnly, "outdated-only", false, "Hide up-to-date tools from output")
	cmd.Flags().BoolVar(&notes, "notes", false, "Fetch latest GitHub release notes for tools with updates")
	cmd.Flags().BoolVar(&security, "security", false, "Query OSV.dev (keyless batch API) for known CVEs and check GitHub repo archived status")
	cmd.Flags().BoolVar(&markdown, "markdown", false, "Emit Markdown report instead of a terminal table")
	cmd.Flags().DurationVar(&timeout, "timeout", 15*time.Second, "Per-request HTTP timeout")

	return cmd
}

// shouldAutoUsePresets returns true when dir is a qakit source checkout
// (assets/presets exists) without a root package.json or pyproject.toml.
func shouldAutoUsePresets(dir string) bool {
	if !toolradar.HasPresetsDir(dir) {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, "package.json")); err == nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, "pyproject.toml")); err == nil {
		return false
	}
	return true
}

func radarSeverityBadge(s toolradar.Severity, plain bool) string {
	if plain {
		switch s {
		case toolradar.SeverityMajor:
			return "[MAJOR]"
		case toolradar.SeverityMinor:
			return "[MINOR]"
		case toolradar.SeverityPatch:
			return "[PATCH]"
		case toolradar.SeverityUpToDate:
			return "[OK]"
		case toolradar.SeverityUnpinned:
			return "[RUNTIME]"
		case toolradar.SeverityError:
			return "[ERROR]"
		default:
			return "[" + strings.ToUpper(string(s)) + "]"
		}
	}
	switch s {
	case toolradar.SeverityMajor:
		return "🔴 major"
	case toolradar.SeverityMinor:
		return "🟡 minor"
	case toolradar.SeverityPatch:
		return "🟢 patch"
	case toolradar.SeverityUpToDate:
		return "✅ ok"
	case toolradar.SeverityUnpinned:
		return "🔵 runtime"
	case toolradar.SeverityError:
		return "❌ error"
	default:
		return string(s)
	}
}

func renderRadarTable(out io.Writer, rep toolradar.Report, dir string, presetsMode, outdatedOnly, plain bool) {
	mode := "project"
	if presetsMode {
		mode = "presets"
	}
	fmt.Fprintf(out, "%sqakit radar mode=%s dir=%s\n\n", headerPrefix("📡", plain), mode, dir)

	var rows []toolradar.Result
	for _, r := range rep.Results {
		if outdatedOnly && r.Severity == toolradar.SeverityUpToDate {
			continue
		}
		rows = append(rows, r)
	}

	if len(rows) == 0 {
		fmt.Fprintf(out, "  %sAll tracked tools are up to date.\n\n", headerPrefix("✅", plain))
	} else {
		nameWidth := 16
		verWidth := 18
		for _, r := range rows {
			if len(r.Target.Name)+2 > nameWidth {
				nameWidth = len(r.Target.Name) + 2
			}
		}
		for _, r := range rows {
			badge := padRight(radarSeverityBadge(r.Severity, plain), radarColumnWidth)
			cur := r.Target.Current
			if cur == "" {
				cur = "-"
			}
			lat := r.Latest
			if lat == "" {
				lat = "-"
			}
			verCol := fmt.Sprintf("%s -> %s", cur, lat)
			if r.Severity == toolradar.SeverityUpToDate {
				verCol = cur
			}
			extra := ""
			if r.Error != "" {
				extra = "error: " + r.Error
			} else if r.ReleaseURL != "" {
				extra = r.ReleaseURL
			}
			if r.Deprecated != "" {
				extra = strings.TrimSpace(extra + " [DEPRECATED: " + r.Deprecated + "]")
			}
			if r.Archived {
				extra = strings.TrimSpace(extra + " [ARCHIVED]")
			}
			if len(r.Vulnerabilities) > 0 {
				ids := make([]string, 0, len(r.Vulnerabilities))
				for _, v := range r.Vulnerabilities {
					ids = append(ids, v.ID)
				}
				extra = strings.TrimSpace(extra + " [CVE: " + strings.Join(ids, ", ") + "]")
			}
			if r.Target.Notes != "" {
				if extra != "" {
					extra += " (" + r.Target.Notes + ")"
				} else {
					extra = r.Target.Notes
				}
			}
			fmt.Fprintf(out, "  %s %s %s %s\n",
				badge,
				padRight(r.Target.Name, nameWidth),
				padRight(verCol, verWidth),
				extra,
			)
		}
		fmt.Fprintln(out)
	}

	// Print fetched release notes if any.
	var withNotes []toolradar.Result
	for _, r := range rows {
		if r.ReleaseNotes != "" {
			withNotes = append(withNotes, r)
		}
	}
	if len(withNotes) > 0 {
		fmt.Fprintf(out, "%sRelease notes:\n\n", headerPrefix("📝", plain))
		for _, r := range withNotes {
			cur := r.Target.Current
			if cur == "" {
				cur = "unpinned"
			}
			fmt.Fprintf(out, "  %s (%s -> %s)\n", r.Target.Name, cur, r.Latest)
			for _, line := range strings.Split(r.ReleaseNotes, "\n") {
				fmt.Fprintf(out, "    %s\n", line)
			}
			fmt.Fprintln(out)
		}
	}

	if len(rep.SchemaDrifts) > 0 {
		fmt.Fprintf(out, "%sSchema drifts:\n", headerPrefix("📐", plain))
		for _, d := range rep.SchemaDrifts {
			fmt.Fprintf(out, "  %s (%s): $schema=%s vs package.json=%s\n", d.File, d.Tool, d.SchemaVersion, d.PackageVersion)
		}
		fmt.Fprintln(out)
	}
	if len(rep.RuntimeDrifts) > 0 {
		fmt.Fprintf(out, "%sRuntime min-version drifts:\n", headerPrefix("⚙", plain))
		for _, d := range rep.RuntimeDrifts {
			fmt.Fprintf(out, "  %s (%s): declared=%s vs doctor=%s\n", d.File, d.Runtime, d.Declared, d.DoctorMin)
		}
		fmt.Fprintln(out)
	}

	fmt.Fprintf(out, "Summary: %d total, %d major, %d minor, %d patch, %d runtime, %d ok, %d errors",
		rep.Summary.Total,
		rep.Summary.Major,
		rep.Summary.Minor,
		rep.Summary.Patch,
		rep.Summary.Unpinned,
		rep.Summary.UpToDate,
		rep.Summary.Errors,
	)
	if rep.Summary.Vulnerable > 0 {
		fmt.Fprintf(out, ", %d vulnerable", rep.Summary.Vulnerable)
	}
	if rep.Summary.Deprecated > 0 {
		fmt.Fprintf(out, ", %d deprecated/archived", rep.Summary.Deprecated)
	}
	if rep.Summary.SchemaDrifts > 0 {
		fmt.Fprintf(out, ", %d schema drift(s)", rep.Summary.SchemaDrifts)
	}
	if rep.Summary.RuntimeDrifts > 0 {
		fmt.Fprintf(out, ", %d runtime drift(s)", rep.Summary.RuntimeDrifts)
	}
	fmt.Fprintln(out)
}
