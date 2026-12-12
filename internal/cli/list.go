package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newListCmd(opts *globalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List available presets, attachable modules, and AI client adapters",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := engine.List()
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if opts.json {
				return writeJSON(out, res)
			}

			plain := isPlainMode(opts.plain, cmd.OutOrStdout())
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
}
