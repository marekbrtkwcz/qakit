package cli

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
)

func newDoctorCmd(opts *globalOptions) *cobra.Command {
	var (
		checkCSV string
		dir      string
	)

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check local runtimes and AI CLI binaries without modifying the system",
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
			missingRequired := 0
			for _, r := range results {
				if !r.Satisfied() && !r.Tool.Optional {
					missingRequired++
				}
			}

			if opts.json {
				payload := struct {
					OS              string               `json:"os"`
					Arch            string               `json:"arch"`
					Dir             string               `json:"dir,omitempty"`
					Preset          string               `json:"preset,omitempty"`
					Modules         []string             `json:"modules,omitempty"`
					MissingRequired int                  `json:"missingRequired"`
					Tools           []doctor.CheckResult `json:"tools"`
				}{
					OS:              runtime.GOOS,
					Arch:            runtime.GOARCH,
					Dir:             dir,
					MissingRequired: missingRequired,
					Tools:           results,
				}
				if m != nil {
					payload.Preset = m.Preset
					payload.Modules = m.Modules
				}
				if err := writeJSON(out, payload); err != nil {
					return err
				}
				if missingRequired > 0 {
					return fmt.Errorf("%d required tool(s) missing", missingRequired)
				}
				return nil
			}

			plain := isPlainMode(opts.plain)
			contextPart := ""
			if m != nil {
				contextPart = fmt.Sprintf(" preset=%s", m.Preset)
				if len(m.Modules) > 0 {
					contextPart += " modules=" + strings.Join(m.Modules, ",")
				}
			}
			fmt.Fprintf(out, "%sqakit doctor (%s/%s)%s\n\n", headerPrefix("🩺", plain), runtime.GOOS, runtime.GOARCH, contextPart)

			for _, r := range results {
				badge := doctorBadge(r.Found, r.Tool.Optional, plain)
				if r.Found {
					versionPart := ""
					if r.Version != "" {
						versionPart = fmt.Sprintf(" (%s)", r.Version)
					}
					fmt.Fprintf(out, "  %s %-13s (%s) -> %s%s\n", badge, r.Tool.Name, r.Tool.Category, r.ResolvedPath, versionPart)
					continue
				}
				fmt.Fprintf(out, "  %s %-13s (%s)\n", badge, r.Tool.Name, r.Tool.Category)
				fmt.Fprintf(out, "             install: %s\n", r.InstallHint)
			}

			if missingRequired > 0 {
				return fmt.Errorf("%d required tool(s) missing", missingRequired)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&checkCSV, "check", "", fmt.Sprintf("Comma-separated tools to check (%s)", strings.Join(doctor.ToolNames(), ",")))
	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory to inspect for .qakit.json preset requirements")
	return cmd
}
