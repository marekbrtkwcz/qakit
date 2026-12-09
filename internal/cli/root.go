package cli

import (
	"github.com/spf13/cobra"
)

// Version is overridden at build time via -ldflags "-X github.com/marekbrtkwcz/qakit/internal/cli.Version=...".
var Version = "0.1.0"

var globalPlain bool

// NewRootCmd builds the root qakit Cobra command.
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:     "qakit",
		Short:   "Portable QA engineering process, skills, and AI client adapters",
		Version: Version,
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			cmd.SilenceUsage = true
		},
	}

	root.PersistentFlags().BoolVar(&globalPlain, "plain", false, "Disable emoji in CLI output (also enabled when NO_COLOR is set)")

	root.AddCommand(
		newAddCmd(),
		newDoctorCmd(),
		newInitCmd(),
		newStatusCmd(),
		newSyncCmd(),
	)

	return root
}
