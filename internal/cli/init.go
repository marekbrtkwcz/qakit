package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/adapter"
	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func newInitCmd(opts *globalOptions) *cobra.Command {
	var (
		preset               string
		overlay              string
		requireSignedOverlay bool
		adaptersCSV          string
		modulesCSV           string
		dir                  string
		goModule             string
		dryRun               bool
		force                bool
		noDetect             bool
		recursive            bool
	)

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize QA skills, agent roles, and AI client adapters in a repository",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			selectedAdapters := splitCSVFlag(adaptersCSV)
			var modules []string // nil = inherit modules from an existing .qakit.json

			if shouldUseInitTUI(cmd, opts.json) {
				wiz, err := runInitWizard(cmd.InOrStdin(), cmd.OutOrStdout(), loadInitWizardDefaults(dir, preset, dryRun))
				if errors.Is(err, huh.ErrUserAborted) {
					fmt.Fprintln(cmd.OutOrStdout(), "Init canceled.")
					return nil
				}
				if err != nil {
					return err
				}
				preset = wiz.Preset
				modules = wiz.Modules
				if modules == nil {
					modules = []string{}
				}
				selectedAdapters = wiz.Adapters
				dir = wiz.Dir
				dryRun = wiz.DryRun
			}

			if cmd.Flags().Changed("modules") {
				modules = []string{}
				for _, m := range strings.Split(modulesCSV, ",") {
					if m = strings.TrimSpace(m); m != "" {
						modules = append(modules, m)
					}
				}
			}

			if recursive {
				return runInitRecursive(cmd, opts, dir, preset, overlay, requireSignedOverlay, selectedAdapters, modules, goModule, dryRun, force, !noDetect)
			}

			res, err := engine.Init(engine.InitOptions{
				Dir:          dir,
				Preset:       preset,
				Overlay:      overlay,
				Modules:      modules,
				Adapters:     selectedAdapters,
				DryRun:       dryRun,
				Force:        force,
				GoModule:     goModule,
				QakitVersion: resolvedVersion(),
				DetectPreset: !noDetect,
				// An --overlay flag is explicit consent; an overlay inherited
				// from an existing .qakit.json still needs approval.
				OverlayApprover:      overlayApprover(cmd, opts, overlay != ""),
				OverlayRequireSigned: requireSignedOverlay,
			})
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if opts.json {
				if err := writeJSON(out, res); err != nil {
					return err
				}
				if res.Conflicts > 0 {
					return exitError(ExitCodeConflicts, fmt.Errorf("init skipped %d managed file(s) with conflicts (exit code %d); re-run with --force to overwrite them", res.Conflicts, ExitCodeConflicts))
				}
				return nil
			}
			plain := isPlainMode(opts.plain, cmd.OutOrStdout())
			mode := "applied"
			icon := "🚀"
			if res.DryRun {
				mode = "dry-run (no files written)"
				icon = "🔍"
			}
			modulesPart := ""
			if len(res.Modules) > 0 {
				modulesPart = " modules=" + strings.Join(res.Modules, ",")
			}
			fmt.Fprintf(out, "%sqakit init [%s] preset=%s%s adapters=%s dir=%s\n",
				headerPrefix(icon, plain), mode, res.Preset, modulesPart, strings.Join(res.Adapters, ","), res.Dir)
			if res.Detected && res.Detection != nil {
				sep := "—"
				if plain {
					sep = "-"
				}
				fmt.Fprintf(out, "%sdetected %s from %s %s suggested only, not installed; re-run with --preset %s to install it (--no-detect silences this)\n",
					headerPrefix("🔍", plain), res.Detection.Preset, strings.Join(res.Detection.Signals, ", "), sep, res.Detection.Preset)
			}
			fmt.Fprintln(out)

			printFileResults(out, res.Files, plain)

			if res.Conflicts > 0 {
				fmt.Fprintf(out, "\n%s%d managed file(s) already existed with different content and were skipped. Re-run with --force to overwrite managed files.\n", headerPrefix("⚠️", plain), res.Conflicts)
			}
			printWarnings(out, res.Warnings, plain, true)
			if !res.DryRun {
				fmt.Fprintf(out, "\n%sManifest written to .qakit.json\n", headerPrefix("📦", plain))
			}
			if res.Conflicts > 0 {
				return exitError(ExitCodeConflicts, fmt.Errorf("init skipped %d managed file(s) with conflicts (exit code %d); re-run with --force to overwrite them", res.Conflicts, ExitCodeConflicts))
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&preset, "preset", "", fmt.Sprintf("Preset to install (%s); omit to keep the preset from an existing .qakit.json, or the %s default on a fresh repository (stack detection only suggests, pass --preset to install it)", strings.Join(assets.AvailablePresets(), ", "), "ai-overlay"))
	cmd.Flags().StringVar(&overlay, "overlay", "", "Optional team overlay directory or Git URL (pass 'none' to clear an existing overlay)")
	cmd.Flags().BoolVar(&requireSignedOverlay, "require-signed-overlay", false, "Require remote Git overlay commits to pass `git verify-commit` and persist overlayRequireSigned in .qakit.json")
	cmd.Flags().StringVar(&adaptersCSV, "adapters", "", fmt.Sprintf("Comma-separated AI client adapters (%s, all); omit to keep adapters from an existing .qakit.json (default all)", strings.Join(adapter.Available(), ", ")))
	cmd.Flags().StringVar(&modulesCSV, "modules", "", fmt.Sprintf("Comma-separated modules to attach (%s); omit to keep modules from an existing .qakit.json", strings.Join(assets.AvailableModules(), ", ")))
	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory")
	cmd.Flags().StringVar(&goModule, "go-module", "", "Optional Go module path for go-api scaffolds (defaults to example.com/<dir-name>)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview planned file changes without writing to disk")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite existing managed files (never overwrites local AGENTS.md)")
	cmd.Flags().BoolVar(&noDetect, "no-detect", false, "Do not even suggest a preset from stack detection (package.json, go.mod, Python project files, playwright.config); keep the ai-overlay default silently")
	cmd.Flags().BoolVar(&recursive, "recursive", false, "Initialize every workspace matching the root .qakit.json \"workspaces\" globs that has no .qakit.json yet (already-initialized ones are skipped; use 'qakit sync --recursive' for them). Requires a root .qakit.json with workspaces globs")

	return cmd
}

func runInitRecursive(cmd *cobra.Command, opts *globalOptions, dir, preset, overlay string, requireSignedOverlay bool, adapters, modules []string, goModule string, dryRun, force, detect bool) error {
	res, err := engine.InitRecursive(engine.InitOptions{
		Dir:                  dir,
		Preset:               preset,
		Overlay:              overlay,
		Adapters:             adapters,
		Modules:              modules,
		DryRun:               dryRun,
		Force:                force,
		GoModule:             goModule,
		QakitVersion:         resolvedVersion(),
		DetectPreset:         detect,
		OverlayApprover:      overlayApprover(cmd, opts, overlay != ""),
		OverlayRequireSigned: requireSignedOverlay,
	})
	if err != nil {
		return err
	}

	out := cmd.OutOrStdout()
	if opts.json {
		if err := writeJSON(out, res); err != nil {
			return err
		}
	} else {
		plain := isPlainMode(opts.plain, out)
		mode := "applied"
		icon := "🚀"
		if dryRun {
			mode = "dry-run (no files written)"
			icon = "🔍"
		}
		fmt.Fprintf(out, "%sqakit init --recursive [%s] root=%s workspaces=%d\n", headerPrefix(icon, plain), mode, res.Root, len(res.Workspaces))
		for _, w := range res.Workspaces {
			fmt.Fprintf(out, "\n== %s ==\n", w.Dir)
			if w.Err != "" {
				fmt.Fprintf(out, "  error: %s\n", w.Err)
				continue
			}
			if w.Skipped != "" {
				fmt.Fprintf(out, "  skip: %s\n", w.Skipped)
				continue
			}
			fmt.Fprintf(out, "  preset=%s adapters=%s\n", w.Init.Preset, strings.Join(w.Init.Adapters, ","))
		}
		if res.Failed() == 0 && res.Conflicts() > 0 {
			fmt.Fprintf(out, "\n%s%d conflict(s) across workspaces; re-run with --force to overwrite managed files.\n", headerPrefix("⚠️", plain), res.Conflicts())
		}
	}
	// Exit codes apply to --json too: a JSON consumer (CI, scripts) must see
	// failed workspaces and conflicts in the exit status, not only in the body.
	if n := res.Failed(); n > 0 {
		return fmt.Errorf("init --recursive failed in %d workspace(s); see the per-workspace errors above (or \"error\" in --json)", n)
	}
	if n := res.Conflicts(); n > 0 {
		return exitError(ExitCodeConflicts, fmt.Errorf("init --recursive skipped %d conflict(s) (exit code %d)", n, ExitCodeConflicts))
	}
	return nil
}

// splitCSVFlag splits a comma-separated flag value, trimming whitespace.
// It returns nil for an empty value so the engine can inherit from an existing .qakit.json.
func splitCSVFlag(csv string) []string {
	if csv == "" {
		return nil
	}
	parts := strings.Split(csv, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
