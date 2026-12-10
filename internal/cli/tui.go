package cli

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/adapter"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

type initWizardResult struct {
	Preset              string
	Modules             []string
	Adapters            []string
	Dir                 string
	DryRun              bool
	HasExistingManifest bool
	ExistingPreset      string
}

var (
	isInteractiveTTY = defaultIsInteractiveTTY
	runInitWizard    = defaultRunInitWizard
)

func shouldUseInitTUI(cmd *cobra.Command, jsonMode bool) bool {
	if jsonMode || cmd.Flags().NFlag() > 0 {
		return false
	}
	return isInteractiveTTY(cmd.InOrStdin(), cmd.OutOrStdout())
}

func loadInitWizardDefaults(dir, defaultPreset string, defaultDryRun bool) initWizardResult {
	res := initWizardResult{
		Preset:   defaultPreset,
		Adapters: adapter.Available(),
		Dir:      dir,
		DryRun:   defaultDryRun,
	}
	if m, err := manifest.Load(dir); err == nil {
		res.HasExistingManifest = true
		res.ExistingPreset = m.Preset
		if m.Preset != "" {
			res.Preset = m.Preset
		}
		res.Modules = append([]string(nil), m.Modules...)
		if len(m.Adapters) > 0 {
			res.Adapters = append([]string(nil), m.Adapters...)
		}
		// Default to dry-run when re-initializing an existing repository so
		// pressing Enter repeatedly never silently overwrites or removes files.
		res.DryRun = true
	}
	return res
}

func defaultIsInteractiveTTY(in io.Reader, out io.Writer) bool {
	inFile, okIn := in.(*os.File)
	outFile, okOut := out.(*os.File)
	if !okIn || !okOut {
		return false
	}
	return term.IsTerminal(int(inFile.Fd())) && term.IsTerminal(int(outFile.Fd()))
}

func defaultRunInitWizard(in io.Reader, out io.Writer, defaults initWizardResult) (initWizardResult, error) {
	selectedPreset := defaults.Preset
	if selectedPreset == "" {
		presets := assets.AvailablePresets()
		if len(presets) > 0 {
			selectedPreset = presets[0]
		}
	}

	availableAdapters := adapter.Available()
	selectedAdapters := append([]string(nil), defaults.Adapters...)
	if len(selectedAdapters) == 0 {
		selectedAdapters = append([]string(nil), availableAdapters...)
	}
	selectedModules := append([]string(nil), defaults.Modules...)

	targetDir := defaults.Dir
	if strings.TrimSpace(targetDir) == "" {
		targetDir = "."
	}

	applyNow := !defaults.DryRun

	presetOpts := make([]huh.Option[string], 0, len(assets.AvailablePresets()))
	for _, p := range assets.AvailablePresets() {
		presetOpts = append(presetOpts, huh.NewOption(presetLabel(p), p))
	}

	adapterOpts := make([]huh.Option[string], 0, len(availableAdapters))
	for _, a := range availableAdapters {
		opt := huh.NewOption(adapterLabel(a), a)
		if slices.Contains(selectedAdapters, a) {
			opt = opt.Selected(true)
		}
		adapterOpts = append(adapterOpts, opt)
	}

	presetDesc := "Template bundle for this repository."
	if defaults.HasExistingManifest {
		presetDesc = fmt.Sprintf("Current preset: %s (from .qakit.json).", defaults.ExistingPreset)
	}

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("QA preset").
				Description(presetDesc).
				Options(presetOpts...).
				Value(&selectedPreset),
		),
		huh.NewGroup(
			huh.NewMultiSelect[string]().
				Title("Optional QA modules").
				Description("Space toggles; uncheck to detach.").
				Height(6).
				OptionsFunc(func() []huh.Option[string] {
					return compatibleModuleOptions(selectedPreset, selectedModules)
				}, &selectedPreset).
				Value(&selectedModules),
		),
		huh.NewGroup(
			huh.NewMultiSelect[string]().
				Title("AI client adapters").
				Description("Shared files are deduplicated.").
				Height(7).
				Options(adapterOpts...).
				Value(&selectedAdapters).
				Validate(func(vals []string) error {
					if len(vals) == 0 {
						return fmt.Errorf("select at least one adapter")
					}
					return nil
				}),
		),
		huh.NewGroup(
			huh.NewInput().
				Title("Target directory").
				Placeholder(".").
				Value(&targetDir).
				Validate(func(v string) error {
					if strings.TrimSpace(v) == "" {
						return fmt.Errorf("target directory cannot be empty")
					}
					return nil
				}),

			huh.NewConfirm().
				TitleFunc(func() string {
					if defaults.HasExistingManifest && selectedPreset != defaults.ExistingPreset {
						return "WARNING: Switch preset and remove old files?"
					}
					if defaults.HasExistingManifest {
						return "Update existing .qakit.json now?"
					}
					return "Write files to disk now?"
				}, &selectedPreset).
				DescriptionFunc(func() string {
					if defaults.HasExistingManifest && selectedPreset != defaults.ExistingPreset {
						return fmt.Sprintf("Switching %s -> %s removes old managed files.", defaults.ExistingPreset, selectedPreset)
					}
					if defaults.HasExistingManifest {
						return "Choose Dry-run to preview changes first."
					}
					return ""
				}, &selectedPreset).
				Affirmative("Apply").
				Negative("Dry-run").
				Value(&applyNow),
		),
	).WithInput(in).WithOutput(out)

	if err := form.Run(); err != nil {
		return initWizardResult{}, err
	}

	return initWizardResult{
		Preset:   selectedPreset,
		Modules:  filterCompatibleModules(selectedPreset, selectedModules),
		Adapters: selectedAdapters,
		Dir:      strings.TrimSpace(targetDir),
		DryRun:   !applyNow,
	}, nil
}

func compatibleModuleOptions(preset string, selected []string) []huh.Option[string] {
	var opts []huh.Option[string]
	for _, mod := range assets.AvailableModules() {
		info, err := assets.LoadModuleInfo(mod)
		if err != nil || !info.SupportsPreset(preset) {
			continue
		}
		opt := huh.NewOption(moduleLabel(mod), mod)
		if slices.Contains(selected, mod) {
			opt = opt.Selected(true)
		}
		opts = append(opts, opt)
	}
	return opts
}

func filterCompatibleModules(preset string, modules []string) []string {
	out := make([]string, 0, len(modules))
	for _, mod := range modules {
		info, err := assets.LoadModuleInfo(mod)
		if err == nil && info.SupportsPreset(preset) {
			out = append(out, mod)
		}
	}
	return out
}

func presetLabel(name string) string {
	switch name {
	case "ai-overlay":
		return "ai-overlay — QA skills, 4 roles & AGENTS.md"
	case "api-only":
		return "api-only — Node + TS + Zod API tests"
	case "perf-k6":
		return "perf-k6 — Grafana k6 + TS profiles"
	case "web-e2e":
		return "web-e2e — Playwright + TS + Zod E2E"
	default:
		return name
	}
}

func moduleLabel(name string) string {
	switch name {
	case "ci-pipeline":
		return "ci-pipeline — GitHub Actions quality gate"
	case "mcp-config":
		return "mcp-config — .mcp.json + MCP skill"
	case "security-reg":
		return "security-reg — Security regression + kill switch"
	case "ux-wcag":
		return "ux-wcag — WCAG 2.1 AA + qa-ux-auditor"
	default:
		return name
	}
}

func adapterLabel(name string) string {
	switch name {
	case "agy":
		return "agy — Antigravity (.agents/skills/)"
	case "claude":
		return "claude — Claude Code (.claude/)"
	case "codex":
		return "codex — Codex CLI (.agents/skills/)"
	case "gemini":
		return "gemini — Gemini CLI (GEMINI.md)"
	case "vibe":
		return "vibe — Mistral Vibe (.vibe/)"
	default:
		return name
	}
}
