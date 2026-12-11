package cli

import (
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
)

// Version is injected at release build time via
// -ldflags "-X github.com/marekbrtkwcz/qakit/internal/cli.Version=...".
// When empty, the module version from `go install ...@vX.Y.Z` build info is used.
var Version = ""

type globalOptions struct {
	plain bool
	json  bool
	yes   bool
}

// resolvedVersion returns the ldflags version, the Go module build version, or "dev".
func resolvedVersion() string {
	if Version != "" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			return strings.TrimPrefix(v, "v")
		}
	}
	return "dev"
}

// NewRootCmd builds the root qakit Cobra command.
func NewRootCmd() *cobra.Command {
	opts := &globalOptions{}

	root := &cobra.Command{
		Use:     "qakit",
		Short:   "Portable QA engineering process, skills, and AI client adapters",
		Version: resolvedVersion(),
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			cmd.SilenceUsage = true
		},
	}

	root.PersistentFlags().BoolVar(&opts.plain, "plain", false, "Disable emoji in CLI output (also enabled when NO_COLOR is set)")
	root.PersistentFlags().BoolVar(&opts.json, "json", false, "Emit machine-readable JSON output")
	root.PersistentFlags().BoolVar(&opts.yes, "yes", false, "Approve fetching remote overlays without prompting (for CI and git hooks)")

	root.AddCommand(
		newAddCmd(opts),
		newDiffCmd(opts),
		newDoctorCmd(opts),
		newInitCmd(opts),
		newListCmd(opts),
		newMCPCmd(),
		newOverlayCmd(opts),
		newRemoveCmd(opts),
		newStatusCmd(opts),
		newSyncCmd(opts),
		newVerifyCmd(opts),
	)

	return root
}
