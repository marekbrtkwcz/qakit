package cli

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
)

func newDoctorCmd(opts *globalOptions) *cobra.Command {
	var checkCSV string

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check local runtimes and AI CLI binaries without modifying the system",
		RunE: func(cmd *cobra.Command, args []string) error {
			var names []string
			if strings.TrimSpace(checkCSV) != "" {
				names = strings.Split(checkCSV, ",")
			}

			results, err := doctor.Run(names, runtime.GOOS, nil)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			missingRequired := 0
			for _, r := range results {
				if !r.Found && !r.Tool.Optional {
					missingRequired++
				}
			}

			if opts.json {
				payload := struct {
					OS              string               `json:"os"`
					Arch            string               `json:"arch"`
					MissingRequired int                  `json:"missingRequired"`
					Tools           []doctor.CheckResult `json:"tools"`
				}{
					OS:              runtime.GOOS,
					Arch:            runtime.GOARCH,
					MissingRequired: missingRequired,
					Tools:           results,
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
			fmt.Fprintf(out, "%sqakit doctor (%s/%s)\n\n", headerPrefix("🩺", plain), runtime.GOOS, runtime.GOARCH)

			for _, r := range results {
				badge := doctorBadge(r.Found, r.Tool.Optional, plain)
				if r.Found {
					fmt.Fprintf(out, "  %s %-8s (%s) -> %s\n", badge, r.Tool.Name, r.Tool.Category, r.ResolvedPath)
					continue
				}
				fmt.Fprintf(out, "  %s %-8s (%s)\n", badge, r.Tool.Name, r.Tool.Category)
				fmt.Fprintf(out, "             install: %s\n", r.InstallHint)
			}

			if missingRequired > 0 {
				return fmt.Errorf("%d required tool(s) missing", missingRequired)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&checkCSV, "check", "", "Comma-separated tools to check (e.g. git,go,node,k6,claude,gemini,vibe,codex,mcp)")
	return cmd
}
