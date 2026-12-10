package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/adapter"
)

type initWizardResult struct {
	Preset   string
	Modules  []string
	Adapters []string
	Dir      string
	DryRun   bool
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
	selectedAdapters := defaults.Adapters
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
		adapterOpts = append(adapterOpts, huh.NewOption(adapterLabel(a), a))
	}

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Select QA preset").
				Description("Choose the template bundle to install into your repository.").
				Options(presetOpts...).
				Value(&selectedPreset),
		),
		huh.NewGroup(
			huh.NewMultiSelect[string]().
				Title("Select optional QA modules").
				Description("Filtered to modules compatible with the selected preset (leave empty for none).").
				OptionsFunc(func() []huh.Option[string] {
					return compatibleModuleOptions(selectedPreset)
				}, &selectedPreset).
				Value(&selectedModules),

			huh.NewMultiSelect[string]().
				Title("Select AI client adapters").
				Description("Shared files (AGENTS.md, .agents/skills/) are automatically deduplicated.").
				Options(adapterOpts...).
				Value(&selectedAdapters).
				Validate(func(vals []string) error {
					if len(vals) == 0 {
						return fmt.Errorf("select at least one adapter")
					}
					return nil
				}),

			huh.NewInput().
				Title("Target repository directory").
				Placeholder(".").
				Value(&targetDir).
				Validate(func(v string) error {
					if strings.TrimSpace(v) == "" {
						return fmt.Errorf("target directory cannot be empty")
					}
					return nil
				}),

			huh.NewConfirm().
				Title("Write files to disk now?").
				Affirmative("Apply").
				Negative("Dry-run preview").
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

func compatibleModuleOptions(preset string) []huh.Option[string] {
	var opts []huh.Option[string]
	for _, mod := range assets.AvailableModules() {
		info, err := assets.LoadModuleInfo(mod)
		if err != nil || !info.SupportsPreset(preset) {
			continue
		}
		label := mod
		if info.Description != "" {
			label = fmt.Sprintf("%s — %s", mod, info.Description)
		}
		opts = append(opts, huh.NewOption(label, mod))
	}
	return opts
}

func filterCompatibleModules(preset string, modules []string) []string {
	var out []string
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
		return "ai-overlay — Portable QA skills, 4 agent roles & AGENTS.md overlay"
	case "api-only":
		return "api-only — Lightweight API & Zod contract testing scaffold"
	case "perf-k6":
		return "perf-k6 — Grafana k6 + TypeScript scenarios with switchable smoke/load/stress/spike/soak profiles"
	case "web-e2e":
		return "web-e2e — Playwright E2E with 3-layer API client, Page Objects & Zod contracts"
	default:
		return name
	}
}

func adapterLabel(name string) string {
	switch name {
	case "agy":
		return "agy — Google Antigravity (AGENTS.md, .agents/skills/)"
	case "claude":
		return "claude — Claude Code (CLAUDE.md, .claude/skills/, .claude/agents/)"
	case "codex":
		return "codex — OpenAI Codex CLI (AGENTS.md, .agents/skills/)"
	case "gemini":
		return "gemini — Gemini CLI (GEMINI.md, .agents/skills/)"
	case "vibe":
		return "vibe — Mistral Vibe CLI (.vibe/agents/, .vibe/prompts/)"
	default:
		return name
	}
}
