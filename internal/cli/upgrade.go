package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
	"github.com/marekbrtkwcz/qakit/internal/version"
)

// UpgradeStatus describes the offline version comparison between the running
// qakit binary and the repository's .qakit.json manifest.
type UpgradeStatus string

const (
	UpgradeStatusUpToDate        UpgradeStatus = "up-to-date"
	UpgradeStatusSyncRecommended UpgradeStatus = "sync-recommended"
	UpgradeStatusBinaryOutdated  UpgradeStatus = "binary-outdated"
	UpgradeStatusDevBuild        UpgradeStatus = "dev-build"
	UpgradeStatusUninitialized   UpgradeStatus = "uninitialized"
)

// UpgradeCheckResult is the machine-readable payload for `qakit upgrade --check`.
type UpgradeCheckResult struct {
	Dir             string        `json:"dir"`
	BinaryVersion   string        `json:"binaryVersion"`
	ManifestVersion string        `json:"manifestVersion,omitempty"`
	Status          UpgradeStatus `json:"status"`
	ActionNeeded    bool          `json:"actionNeeded"`
	Recommendation  string        `json:"recommendation"`
}

func evaluateUpgrade(dir, binaryVersion string) (UpgradeCheckResult, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	res := UpgradeCheckResult{
		Dir:           dir,
		BinaryVersion: binaryVersion,
	}
	m, err := manifest.Load(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			res.Status = UpgradeStatusUninitialized
			res.Recommendation = "No .qakit.json found in this directory; run 'qakit init' to initialize."
			return res, nil
		}
		return UpgradeCheckResult{}, err
	}
	res.ManifestVersion = m.QakitVersion

	bin := strings.TrimSpace(binaryVersion)
	man := strings.TrimSpace(m.QakitVersion)
	if bin == "" || bin == "dev" || man == "" || man == "dev" {
		res.Status = UpgradeStatusDevBuild
		res.Recommendation = "Running a local/dev build or manifest without a release tag; compare releases manually."
		return res, nil
	}

	cmp := version.Compare(bin, man)
	switch {
	case cmp == 0:
		res.Status = UpgradeStatusUpToDate
		res.Recommendation = "Binary and .qakit.json are on the same version."
	case cmp > 0:
		res.Status = UpgradeStatusSyncRecommended
		res.ActionNeeded = true
		res.Recommendation = fmt.Sprintf("Binary (%s) is newer than .qakit.json (%s); run 'qakit sync' to update managed files.", bin, man)
	default:
		res.Status = UpgradeStatusBinaryOutdated
		res.ActionNeeded = true
		res.Recommendation = fmt.Sprintf("Binary (%s) is older than .qakit.json (%s); upgrade qakit (brew upgrade qakit / scoop update qakit / winget upgrade / go install) before syncing.", bin, man)
	}
	return res, nil
}

func newUpgradeCmd(opts *globalOptions) *cobra.Command {
	var (
		dir   string
		check bool
	)

	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "📈 Check binary version against .qakit.json offline and recommend sync or binary upgrade",
		Long: "Compares the running qakit binary version against qakitVersion in .qakit.json\n" +
			"(strictly offline — never phones home).\n\n" +
			"With --check, exits with code 2 when `qakit sync` or a binary upgrade is recommended.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := evaluateUpgrade(dir, resolvedVersion())
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if opts.json {
				if err := writeJSON(out, res); err != nil {
					return err
				}
				if check && res.ActionNeeded {
					return exitError(ExitCodeDrift, fmt.Errorf("upgrade check: %s (exit code %d)", res.Status, ExitCodeDrift))
				}
				return nil
			}

			plain := isPlainMode(opts.plain, out)
			fmt.Fprintf(out, "%sqakit upgrade dir=%s\n\n", headerPrefix("⬆️", plain), res.Dir)
			fmt.Fprintf(out, "  Binary:   %s\n", res.BinaryVersion)
			if res.ManifestVersion != "" {
				fmt.Fprintf(out, "  Manifest: %s\n", res.ManifestVersion)
			}
			fmt.Fprintf(out, "  Status:   %s\n", res.Status)
			fmt.Fprintf(out, "\n%s%s\n", headerPrefix("💡", plain), res.Recommendation)

			if check && res.ActionNeeded {
				return exitError(ExitCodeDrift, fmt.Errorf("upgrade check: %s (exit code %d)", res.Status, ExitCodeDrift))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory containing .qakit.json")
	cmd.Flags().BoolVar(&check, "check", false, "Exit with code 2 when sync or a binary upgrade is recommended")
	return cmd
}
