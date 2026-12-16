package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/adapter"
	"github.com/marekbrtkwcz/qakit/internal/engine"
)

var (
	runNPMInstall        = defaultRunNPMInstall
	runPlaywrightInstall = defaultRunPlaywrightInstall
)

func runCommandInDir(dir, binary string, args []string, missingHint string, stdout, stderr io.Writer) error {
	if _, err := exec.LookPath(binary); err != nil {
		return fmt.Errorf("%s not found on PATH; install Node.js and run %q in %s", binary, missingHint, dir)
	}
	cmd := exec.Command(binary, args...)
	cmd.Dir = dir
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s in %s failed: %w", missingHint, dir, err)
	}
	return nil
}

func defaultRunNPMInstall(dir string, stdout, stderr io.Writer) error {
	return runCommandInDir(dir, "npm", []string{"install"}, "npm install", stdout, stderr)
}

func defaultRunPlaywrightInstall(dir string, stdout, stderr io.Writer) error {
	return runCommandInDir(dir, "npx", []string{"playwright", "install", "chromium"}, "npx playwright install chromium", stdout, stderr)
}

func hasPackageJSON(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "package.json"))
	return err == nil && !info.IsDir()
}

// presetNeedsPlaywrightChromium reports whether the preset ships Playwright
// and therefore needs `npx playwright install chromium` after npm install.
// web-scraping launches Chromium when RENDER_JS=true.
func presetNeedsPlaywrightChromium(preset string) bool {
	return preset == "web-e2e" || preset == "web-scraping"
}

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
		installDeps          bool
		noGit                bool
	)

	cmd := &cobra.Command{
		Use:   "init",
		Short: "🚀 Initialize QA skills, agent roles, and AI client adapters in a repository",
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
				installDeps = wiz.InstallDeps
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
				return runInitRecursive(cmd, opts, dir, preset, overlay, requireSignedOverlay, selectedAdapters, modules, goModule, dryRun, force, !noDetect, installDeps, !noGit)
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
				GitInit:              !noGit,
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
				if installDeps && !res.DryRun && hasPackageJSON(res.Dir) {
					if err := runNPMInstall(res.Dir, cmd.ErrOrStderr(), cmd.ErrOrStderr()); err != nil {
						return err
					}
					if presetNeedsPlaywrightChromium(res.Preset) {
						if err := runPlaywrightInstall(res.Dir, cmd.ErrOrStderr(), cmd.ErrOrStderr()); err != nil {
							return err
						}
					}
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
			sep := "—"
			if plain {
				sep = "-"
			}
			if res.Detected && res.Detection != nil {
				fmt.Fprintf(out, "%sdetected %s from %s %s suggested only, not installed; re-run with --preset %s to install it (--no-detect silences this)\n",
					headerPrefix("🔍", plain), res.Detection.Preset, strings.Join(res.Detection.Signals, ", "), sep, res.Detection.Preset)
			}
			if len(res.SuggestedModules) > 0 {
				var names, reasons []string
				for _, s := range res.SuggestedModules {
					names = append(names, s.Module)
					reasons = append(reasons, s.Module+" ("+s.Reason+")")
				}
				fmt.Fprintf(out, "%ssuggested modules: %s %s attach with --modules %s or 'qakit add <module>' (--no-detect silences this)\n",
					headerPrefix("💡", plain), strings.Join(reasons, "; "), sep, strings.Join(names, ","))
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
			if res.Git != nil {
				fmt.Fprintf(out, "\n%sGit: %s\n", headerPrefix("🌱", plain), gitSummary(res.Git))
			}
			if res.Conflicts > 0 {
				return exitError(ExitCodeConflicts, fmt.Errorf("init skipped %d managed file(s) with conflicts (exit code %d); re-run with --force to overwrite them", res.Conflicts, ExitCodeConflicts))
			}
			if installDeps {
				switch {
				case res.DryRun && (hasPackageJSON(res.Dir) || presetHasPackageJSON(res.Preset)):
					if presetNeedsPlaywrightChromium(res.Preset) {
						fmt.Fprintf(out, "\n%sdry-run: would run npm install and npx playwright install chromium in %s\n", headerPrefix("🔍", plain), res.Dir)
					} else {
						fmt.Fprintf(out, "\n%sdry-run: would run npm install in %s\n", headerPrefix("🔍", plain), res.Dir)
					}
				case !res.DryRun && hasPackageJSON(res.Dir):
					fmt.Fprintf(out, "\n%sRunning npm install in %s...\n", headerPrefix("📦", plain), res.Dir)
					if err := runNPMInstall(res.Dir, out, cmd.ErrOrStderr()); err != nil {
						return err
					}
					fmt.Fprintf(out, "\n%sDependencies installed.\n", headerPrefix("✅", plain))
					if presetNeedsPlaywrightChromium(res.Preset) {
						fmt.Fprintf(out, "\n%sInstalling Playwright Chromium in %s...\n", headerPrefix("🌐", plain), res.Dir)
						if err := runPlaywrightInstall(res.Dir, out, cmd.ErrOrStderr()); err != nil {
							return err
						}
						fmt.Fprintf(out, "\n%sPlaywright Chromium installed.\n", headerPrefix("✅", plain))
					}
					fmt.Fprintln(out, "Next: npm run menu")
				case !res.DryRun:
					fmt.Fprintf(out, "\n%sSkipping --install (no package.json in %s)\n", headerPrefix("ℹ️", plain), res.Dir)
				}
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&preset, "preset", "", fmt.Sprintf("Preset to install (%s); omit to keep the preset from an existing .qakit.json, or the %s default on a fresh repository (stack detection only suggests, pass --preset to install it)", strings.Join(assets.AvailablePresets(), ", "), "ai-overlay"))
	cmd.Flags().StringVar(&overlay, "overlay", "", "Optional team overlay directory or Git URL (pass 'none' to clear an existing overlay)")
	cmd.Flags().BoolVar(&requireSignedOverlay, "require-signed-overlay", false, "Require remote Git overlay commits to pass git verify-commit and persist overlayRequireSigned in .qakit.json")
	cmd.Flags().StringVar(&adaptersCSV, "adapters", "", fmt.Sprintf("Comma-separated AI client adapters (%s, all); omit to keep adapters from an existing .qakit.json (default all)", strings.Join(adapter.Available(), ", ")))
	cmd.Flags().StringVar(&modulesCSV, "modules", "", fmt.Sprintf("Comma-separated modules to attach (%s); omit to keep modules from an existing .qakit.json", strings.Join(assets.AvailableModules(), ", ")))
	cmd.Flags().StringVar(&dir, "dir", ".", "Target repository directory")
	cmd.Flags().StringVar(&goModule, "go-module", "", "Optional Go module path for go-api scaffolds (defaults to example.com/<dir-name>)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview planned file changes without writing to disk")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite existing managed files (never overwrites local AGENTS.md)")
	cmd.Flags().BoolVar(&noDetect, "no-detect", false, "Do not even suggest a preset from stack detection (package.json, go.mod, Python project files, playwright.config); keep the ai-overlay default silently")
	cmd.Flags().BoolVar(&recursive, "recursive", false, "Initialize every workspace matching the root .qakit.json \"workspaces\" globs that has no .qakit.json yet (already-initialized ones are skipped; use 'qakit sync --recursive' for them). Requires a root .qakit.json with workspaces globs")
	cmd.Flags().BoolVar(&installDeps, "install", false, "Run npm install in the target directory after creating files (plus npx playwright install chromium for web-e2e and web-scraping; skipped on --dry-run)")
	cmd.Flags().BoolVar(&noGit, "no-git", false, "Do not create a Git repository. By default init runs 'git init -b main' plus one initial commit of the files it wrote when the target is not already inside a Git work tree (a nested repository is never created, and git-hooks attaches core.hooksPath=.githooks)")

	return cmd
}

func runInitRecursive(cmd *cobra.Command, opts *globalOptions, dir, preset, overlay string, requireSignedOverlay bool, adapters, modules []string, goModule string, dryRun, force, detect, installDeps, gitInit bool) error {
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
		GitInit:              gitInit,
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
			if w.Init.Git != nil {
				fmt.Fprintf(out, "  git: %s\n", gitSummary(w.Init.Git))
			}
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
	if installDeps && !dryRun {
		installOut := out
		if opts.json {
			installOut = cmd.ErrOrStderr()
		}
		for _, w := range res.Workspaces {
			if w.Err == "" && w.Skipped == "" && hasPackageJSON(w.Dir) {
				if err := runNPMInstall(w.Dir, installOut, cmd.ErrOrStderr()); err != nil {
					return err
				}
				if presetNeedsPlaywrightChromium(w.Init.Preset) {
					if err := runPlaywrightInstall(w.Dir, installOut, cmd.ErrOrStderr()); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

// gitSummary renders the init Git step for both the single-repository output
// and the --recursive workspace listing.
func gitSummary(g *engine.GitInitResult) string {
	switch {
	case g.Skipped != "":
		return g.Skipped
	case g.Initialized:
		summary := "initialized on branch " + g.Branch
		if g.Commit != "" {
			summary += " (commit " + g.Commit + ")"
		}
		if g.Files > 0 {
			summary += fmt.Sprintf(", %d file(s) committed", g.Files)
		}
		return summary
	}
	return "nothing to do"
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
