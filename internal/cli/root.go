package cli

import (
	"regexp"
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

// pseudoVersionRe matches the timestamp-and-commit suffix of a Go module
// pseudo-version (e.g. v0.9.1-0.20261211231815-25c4295900e9).
var pseudoVersionRe = regexp.MustCompile(`\d{14}-[0-9a-f]{12}`)

// resolvedVersion returns the ldflags version, the Go module build version, or "dev".
func resolvedVersion() string {
	if Version != "" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		return moduleBuildVersion(info.Main.Version)
	}
	return "dev"
}

// moduleBuildVersion maps Go build-info module versions to a qakit version.
// Only real tagged releases (`go install ...@vX.Y.Z`, including pre-release
// tags like vX.Y.Z-rc.1) are reported as such. Local builds from a checkout
// carry a pseudo-version and/or `+dirty` build metadata: those name no
// published release, so they are reported as "dev" — otherwise they would be
// written into .qakit.json, silently disable the downgrade guard (non-numeric
// versions compare as equal), and make ci-pipeline pin a non-existent release.
func moduleBuildVersion(v string) string {
	if v == "" || v == "(devel)" || strings.Contains(v, "+") || pseudoVersionRe.MatchString(v) {
		return "dev"
	}
	return strings.TrimPrefix(v, "v")
}

// NewRootCmd builds the root qakit Cobra command.
func NewRootCmd() *cobra.Command {
	opts := &globalOptions{}

	root := &cobra.Command{
		Use:     "qakit",
		Short:   "🧪 Portable QA engineering process, skills, and AI client adapters",
		Version: resolvedVersion(),
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			cmd.SilenceUsage = true
		},
	}

	root.PersistentFlags().BoolVar(&opts.plain, "plain", false, "Disable emoji in CLI output (also enabled when NO_COLOR is set or stdout is not a terminal)")
	root.PersistentFlags().BoolVar(&opts.json, "json", false, "Emit machine-readable JSON output")
	root.PersistentFlags().BoolVar(&opts.yes, "yes", false, "Approve prompts and non-interactive confirmations without asking (remote overlays, git hooks, quarantine changes)")

	root.AddGroup(
		&cobra.Group{ID: "setup", Title: "Setup & Sync:"},
		&cobra.Group{ID: "gates", Title: "Quality Gates:"},
		&cobra.Group{ID: "reporting", Title: "Reporting & Diagnostics:"},
		&cobra.Group{ID: "ai", Title: "AI & MCP:"},
	)

	root.AddCommand(
		newAddCmd(opts),
		newAuditCmd(opts),
		newCheckCmd(opts),
		newDiffCmd(opts),
		newDoctorCmd(opts),
		newExplainCmd(opts),
		newGenCmd(opts),
		newInitCmd(opts),
		newListCmd(opts),
		newMCPCmd(),
		newMutationCmd(opts),
		newOverlayCmd(opts),
		newQuarantineCmd(opts),
		newRadarCmd(opts),
		newRemoveCmd(opts),
		newReportCmd(opts),
		newStatusCmd(opts),
		newSyncCmd(opts),
		newTraceCmd(opts),
		newUninstallCmd(opts),
		newUpgradeCmd(opts),
		newVerifyCmd(opts),
		newWatchCmd(opts),
	)

	// Assign every command to its help group; commands left unmapped (e.g.
	// upgrade) stay in cobra's "Additional Commands" section.
	for name, group := range commandGroups {
		for _, c := range root.Commands() {
			if c.Name() == name {
				c.GroupID = group
			}
		}
	}

	return root
}

// commandGroups maps command names to the --help group IDs declared above.
var commandGroups = map[string]string{
	"add":        "setup",
	"init":       "setup",
	"overlay":    "setup",
	"remove":     "setup",
	"sync":       "setup",
	"uninstall":  "setup",
	"audit":      "gates",
	"check":      "gates",
	"gen":        "gates",
	"mutation":   "gates",
	"quarantine": "gates",
	"trace":      "gates",
	"verify":     "gates",
	"watch":      "gates",
	"diff":       "reporting",
	"doctor":     "reporting",
	"explain":    "reporting",
	"list":       "reporting",
	"radar":      "reporting",
	"report":     "reporting",
	"status":     "reporting",
	"mcp":        "ai",
}
