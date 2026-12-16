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
	"github.com/marekbrtkwcz/qakit/internal/engine"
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
	InstallDeps         bool
	// DetectedFrom holds the stack signals the proposed preset came from
	// (empty when the preset came from a flag or an existing .qakit.json).
	DetectedFrom string
}

var (
	isInteractiveTTY = defaultIsInteractiveTTY
	runInitWizard    = defaultRunInitWizard
	wizardAccessible = false
)

func shouldUseInitTUI(cmd *cobra.Command, jsonMode bool) bool {
	if jsonMode {
		return false
	}
	nonGlobalFlags := cmd.Flags().NFlag()
	for _, name := range []string{"plain", "yes"} {
		if cmd.Flags().Changed(name) {
			nonGlobalFlags--
		}
	}
	if nonGlobalFlags > 0 {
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
	} else if res.Preset == "" {
		// Fresh repository: propose the preset the stack files point at instead
		// of defaulting to ai-overlay.
		if det := engine.DetectStack(dir); det.Preset != "" {
			res.Preset = det.Preset
			res.DetectedFrom = strings.Join(det.Signals, ", ")
		}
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

func configureForm(f *huh.Form, in io.Reader, out io.Writer) *huh.Form {
	f = f.WithInput(in).WithOutput(out)
	if wizardAccessible {
		f = f.WithAccessible(true)
	}
	return f
}

func defaultRunInitWizard(in io.Reader, out io.Writer, defaults initWizardResult) (initWizardResult, error) {
	targetDir := strings.TrimSpace(defaults.Dir)
	if targetDir == "" {
		targetDir = "."
	}

	// Step 1: Choose target directory first so existing .qakit.json defaults
	// are loaded from the actual destination rather than always from ".".
	dirForm := configureForm(
		huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("Target directory").
					Description("Path to the repository to initialize or update.").
					Placeholder(".").
					Value(&targetDir).
					Validate(func(v string) error {
						if strings.TrimSpace(v) == "" {
							return fmt.Errorf("target directory cannot be empty")
						}
						return nil
					}),
			),
		),
		in, out,
	)
	if err := dirForm.Run(); err != nil {
		return initWizardResult{}, err
	}
	targetDir = strings.TrimSpace(targetDir)

	// Reload manifest defaults from the chosen target directory. If the user
	// pointed Step 1 at a different directory than the initial default, do not
	// leak the initial directory's preset or dry-run default into it.
	baseDir := strings.TrimSpace(defaults.Dir)
	if baseDir == "" {
		baseDir = "."
	}
	presetFallback, dryRunFallback := defaults.Preset, defaults.DryRun
	if targetDir != baseDir {
		presetFallback, dryRunFallback = "", false
	}
	loaded := loadInitWizardDefaults(targetDir, presetFallback, dryRunFallback)
	selectedPreset := loaded.Preset
	if selectedPreset == "" {
		presets := assets.AvailablePresets()
		if len(presets) > 0 {
			selectedPreset = presets[0]
		}
	}

	presetOpts := make([]huh.Option[string], 0, len(assets.AvailablePresets()))
	for _, p := range assets.AvailablePresets() {
		presetOpts = append(presetOpts, huh.NewOption(presetLabel(p), p))
	}

	presetDesc := "Template bundle for this repository."
	if loaded.HasExistingManifest {
		presetDesc = fmt.Sprintf("Existing .qakit.json detected in %s (current preset: %s).", targetDir, loaded.ExistingPreset)
	} else if loaded.DetectedFrom != "" {
		presetDesc = fmt.Sprintf("Detected from %s — change it if that is not the stack you want.", loaded.DetectedFrom)
	}

	// Step 2: Choose preset before building the module MultiSelect so module
	// options are static for the chosen preset and pre-selected values are preserved.
	presetForm := configureForm(
		huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[string]().
					Title("QA preset").
					Description(presetDesc).
					Options(presetOpts...).
					Value(&selectedPreset),
			),
		),
		in, out,
	)
	if err := presetForm.Run(); err != nil {
		return initWizardResult{}, err
	}

	availableAdapters := adapter.Available()
	selectedAdapters := append([]string(nil), loaded.Adapters...)
	if len(selectedAdapters) == 0 {
		selectedAdapters = append([]string(nil), availableAdapters...)
	}

	selectedModules := filterCompatibleModules(selectedPreset, loaded.Modules)
	moduleOpts := compatibleModuleOptions(selectedPreset, selectedModules)

	adapterOpts := make([]huh.Option[string], 0, len(availableAdapters))
	for _, a := range availableAdapters {
		opt := huh.NewOption(adapterLabel(a), a)
		if slices.Contains(selectedAdapters, a) {
			opt = opt.Selected(true)
		}
		adapterOpts = append(adapterOpts, opt)
	}

	applyNow := !loaded.DryRun
	confirmTitle := "Write files to disk now?"
	confirmDesc := ""
	switch {
	case loaded.HasExistingManifest && selectedPreset != loaded.ExistingPreset:
		confirmTitle = "WARNING: Switch preset and remove old files?"
		confirmDesc = fmt.Sprintf("Switching %s -> %s removes old managed files.", loaded.ExistingPreset, selectedPreset)
	case loaded.HasExistingManifest:
		confirmTitle = "Update existing .qakit.json now?"
		confirmDesc = "Choose Dry-run to preview changes first."
	}

	// Step 3: Modules (with static preset-compatible options), adapters, and confirm.
	optionsForm := configureForm(
		huh.NewForm(
			huh.NewGroup(
				huh.NewMultiSelect[string]().
					Title("Optional QA modules").
					Description("Space toggles; uncheck to detach.").
					Height(6).
					Options(moduleOpts...).
					Value(&selectedModules),
			),
			huh.NewGroup(
				huh.NewMultiSelect[string]().
					Title("AI client adapters").
					Description("Shared files are deduplicated.").
					Height(10).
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
				huh.NewConfirm().
					Title(confirmTitle).
					Description(confirmDesc).
					Affirmative("Apply").
					Negative("Dry-run").
					Value(&applyNow),
			),
		),
		in, out,
	)
	if err := optionsForm.Run(); err != nil {
		return initWizardResult{}, err
	}

	installDeps := false
	if applyNow && presetHasPackageJSON(selectedPreset) {
		installDeps = true
		installTitle := "Run npm install now?"
		installDesc := "Installs Node.js dependencies from package.json."
		if presetNeedsPlaywrightChromium(selectedPreset) {
			installTitle = "Run npm install and install Playwright Chromium now?"
			installDesc = "Installs Node.js dependencies and Chromium browser for Playwright."
		}
		installForm := configureForm(
			huh.NewForm(
				huh.NewGroup(
					huh.NewConfirm().
						Title(installTitle).
						Description(installDesc).
						Affirmative("Yes").
						Negative("No").
						Value(&installDeps),
				),
			),
			in, out,
		)
		if err := installForm.Run(); err != nil {
			return initWizardResult{}, err
		}
	}

	return initWizardResult{
		Preset:              selectedPreset,
		Modules:             filterCompatibleModules(selectedPreset, selectedModules),
		Adapters:            selectedAdapters,
		Dir:                 targetDir,
		DryRun:              !applyNow,
		HasExistingManifest: loaded.HasExistingManifest,
		ExistingPreset:      loaded.ExistingPreset,
		InstallDeps:         installDeps,
	}, nil
}

func presetHasPackageJSON(preset string) bool {
	bundle, err := assets.LoadBundle(preset)
	if err != nil {
		return false
	}
	for _, f := range bundle.Files {
		if f.Path == "package.json" {
			return true
		}
	}
	return false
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

func formatCatalogLabel(name, description string) string {
	if description == "" || description == name {
		return name
	}
	return name + " — " + description
}

func presetLabel(name string) string {
	if catalog, err := engine.List(); err == nil {
		for _, p := range catalog.Presets {
			if p.Name == name {
				return formatCatalogLabel(name, p.Description)
			}
		}
	}
	return name
}

func moduleLabel(name string) string {
	if info, err := assets.LoadModuleInfo(name); err == nil {
		return formatCatalogLabel(name, info.Description)
	}
	return name
}

func adapterLabel(name string) string {
	if catalog, err := engine.List(); err == nil {
		for _, a := range catalog.Adapters {
			if a.Name == name {
				return formatCatalogLabel(name, a.Description)
			}
		}
	}
	return name
}
