package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/huh"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/adapter"
)

func TestInitUsesTUIWhenTTYAndNoFlags(t *testing.T) {
	dir := t.TempDir()

	origTTY := isInteractiveTTY
	origWizard := runInitWizard
	t.Cleanup(func() {
		isInteractiveTTY = origTTY
		runInitWizard = origWizard
	})

	isInteractiveTTY = func(io.Reader, io.Writer) bool { return true }
	wizardCalled := false
	runInitWizard = func(_ io.Reader, _ io.Writer, _ initWizardResult) (initWizardResult, error) {
		wizardCalled = true
		return initWizardResult{
			Preset:   "ai-overlay",
			Modules:  []string{"mcp-config"},
			Adapters: []string{"claude"},
			Dir:      dir,
			DryRun:   false,
		}, nil
	}

	var stdout, stderr bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"init"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	if !wizardCalled {
		t.Fatalf("expected interactive TUI wizard to be invoked in TTY with no flags")
	}
	if _, err := os.Stat(filepath.Join(dir, "CLAUDE.md")); err != nil {
		t.Fatalf("expected CLAUDE.md to be created from wizard selection: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".mcp.json")); err != nil {
		t.Fatalf("expected .mcp.json to be created from wizard module selection: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "GEMINI.md")); !os.IsNotExist(err) {
		t.Fatalf("expected GEMINI.md not to be created when only claude was selected")
	}
}

func TestCompatibleModuleFiltering(t *testing.T) {
	k6Opts := compatibleModuleOptions("perf-k6", []string{"ci-pipeline"})
	foundCI := false
	for _, opt := range k6Opts {
		if opt.Value == "ux-wcag" || opt.Value == "security-reg" {
			t.Errorf("module %q should not be offered for perf-k6", opt.Value)
		}
		if opt.Value == "ci-pipeline" {
			foundCI = true
		}
	}
	if !foundCI {
		t.Fatalf("expected ci-pipeline to be offered for perf-k6")
	}

	filtered := filterCompatibleModules("perf-k6", []string{"ux-wcag", "security-reg", "ci-pipeline", "mcp-config"})
	if strings.Join(filtered, ",") != "ci-pipeline,mcp-config" {
		t.Fatalf("unexpected filtered modules: %v", filtered)
	}
}

func TestInitTUILoadsExistingManifestDefaultsAndAllowsDetachingModules(t *testing.T) {
	dir := t.TempDir()

	// Seed an existing web-e2e repo with ci-pipeline attached.
	var seedOut, seedErr bytes.Buffer
	seedCmd := NewRootCmd()
	seedCmd.SetOut(&seedOut)
	seedCmd.SetErr(&seedErr)
	seedCmd.SetArgs([]string{"init", "--preset", "web-e2e", "--adapters", "agy,claude", "--modules", "ci-pipeline", "--dir", dir, "--plain"})
	if err := seedCmd.Execute(); err != nil {
		t.Fatalf("seed init failed: %v", err)
	}

	origTTY := isInteractiveTTY
	origWizard := runInitWizard
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() {
		isInteractiveTTY = origTTY
		runInitWizard = origWizard
		_ = os.Chdir(origWD)
	})

	isInteractiveTTY = func(io.Reader, io.Writer) bool { return true }
	var capturedDefaults initWizardResult
	runInitWizard = func(_ io.Reader, _ io.Writer, defaults initWizardResult) (initWizardResult, error) {
		capturedDefaults = defaults
		// Keep preset & adapters, detach all modules, apply.
		return initWizardResult{
			Preset:   defaults.Preset,
			Modules:  []string{},
			Adapters: defaults.Adapters,
			Dir:      dir,
			DryRun:   false,
		}, nil
	}

	var stdout, stderr bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"init"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("re-init via TUI failed: %v", err)
	}

	if !capturedDefaults.HasExistingManifest || capturedDefaults.Preset != "web-e2e" || capturedDefaults.ExistingPreset != "web-e2e" {
		t.Fatalf("expected wizard defaults loaded from .qakit.json (web-e2e), got %+v", capturedDefaults)
	}
	if !capturedDefaults.DryRun {
		t.Fatalf("expected DryRun=true by default when re-initializing existing repo")
	}
	if strings.Join(capturedDefaults.Modules, ",") != "ci-pipeline" {
		t.Fatalf("expected existing module ci-pipeline pre-selected, got %v", capturedDefaults.Modules)
	}
	if strings.Join(capturedDefaults.Adapters, ",") != "agy,claude" {
		t.Fatalf("expected existing adapters [agy claude] pre-selected, got %v", capturedDefaults.Adapters)
	}

	// Verify ci-pipeline was actually detached and its managed workflow removed.
	if _, err := os.Stat(filepath.Join(dir, ".github", "workflows", "qa-quality-gates.yml")); !os.IsNotExist(err) {
		t.Fatalf("expected detached ci-pipeline workflow to be removed from disk")
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents", "skills", "qa-web-e2e", "SKILL.md")); err != nil {
		t.Fatalf("expected web-e2e skill preserved on re-init: %v", err)
	}
}

func TestInitSkipsTUIWhenFlagsProvidedInTTY(t *testing.T) {
	dir := t.TempDir()

	origTTY := isInteractiveTTY
	origWizard := runInitWizard
	t.Cleanup(func() {
		isInteractiveTTY = origTTY
		runInitWizard = origWizard
	})

	isInteractiveTTY = func(io.Reader, io.Writer) bool { return true }
	runInitWizard = func(_ io.Reader, _ io.Writer, _ initWizardResult) (initWizardResult, error) {
		t.Fatalf("TUI wizard must not run when flags are explicitly provided")
		return initWizardResult{}, nil
	}

	var stdout, stderr bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"init", "--dir", dir, "--adapters", "agy", "--dry-run"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("flag-first init failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "dry-run") {
		t.Fatalf("expected dry-run output, got:\n%s", stdout.String())
	}
}

func TestInitSkipsTUIWhenNotTTY(t *testing.T) {
	dir := t.TempDir()

	origTTY := isInteractiveTTY
	origWizard := runInitWizard
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() {
		isInteractiveTTY = origTTY
		runInitWizard = origWizard
		_ = os.Chdir(origWD)
	})

	isInteractiveTTY = func(io.Reader, io.Writer) bool { return false }
	runInitWizard = func(_ io.Reader, _ io.Writer, _ initWizardResult) (initWizardResult, error) {
		t.Fatalf("TUI wizard must not run outside a TTY")
		return initWizardResult{}, nil
	}

	var stdout, stderr bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"init"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("non-TTY init failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".qakit.json")); err != nil {
		t.Fatalf("expected .qakit.json to be created in non-TTY default mode: %v", err)
	}
}

func TestInitHandlesTUICancelGracefully(t *testing.T) {
	origTTY := isInteractiveTTY
	origWizard := runInitWizard
	t.Cleanup(func() {
		isInteractiveTTY = origTTY
		runInitWizard = origWizard
	})

	isInteractiveTTY = func(io.Reader, io.Writer) bool { return true }
	runInitWizard = func(_ io.Reader, _ io.Writer, _ initWizardResult) (initWizardResult, error) {
		return initWizardResult{}, huh.ErrUserAborted
	}

	var stdout, stderr bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"init"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("expected clean exit on user abort, got error: %v", err)
	}
	if !strings.Contains(stdout.String(), "Init canceled.") {
		t.Fatalf("expected cancellation message, got:\n%s", stdout.String())
	}
}

func TestRunInitWizardRealFormLoadsTargetDirManifestAndPreservesModules(t *testing.T) {
	// Seed a target repository in a separate temp dir (not CWD) with existing manifest & modules.
	targetDir := t.TempDir()
	var seedOut, seedErr bytes.Buffer
	seedCmd := NewRootCmd()
	seedCmd.SetOut(&seedOut)
	seedCmd.SetErr(&seedErr)
	seedCmd.SetArgs([]string{
		"init",
		"--preset", "web-e2e",
		"--adapters", "agy,claude",
		"--modules", "ci-pipeline,mcp-config",
		"--dir", targetDir,
		"--plain",
	})
	if err := seedCmd.Execute(); err != nil {
		t.Fatalf("seed init failed: %v", err)
	}

	origAccessible := wizardAccessible
	t.Cleanup(func() {
		wizardAccessible = origAccessible
	})
	wizardAccessible = true

	// Accessible huh.Form prompts:
	// 1. Target directory -> enter targetDir
	// 2. QA preset (Select) -> empty line accepts pre-selected web-e2e
	// 3. Optional QA modules (MultiSelect) -> empty line keeps pre-selected ci-pipeline & mcp-config
	// 4. AI client adapters (MultiSelect) -> empty line keeps pre-selected agy & claude
	// 5. Confirm Apply/Dry-run -> empty line keeps default Dry-run (true) for existing manifest
	input := strings.NewReader(targetDir + "\n\n\n\n\n")
	var out bytes.Buffer

	res, err := defaultRunInitWizard(input, &out, initWizardResult{
		Preset: "ai-overlay",
		Dir:    ".",
		DryRun: false,
	})
	if err != nil {
		t.Fatalf("defaultRunInitWizard failed: %v\noutput:\n%s", err, out.String())
	}

	if res.Dir != targetDir {
		t.Errorf("expected Dir=%q, got %q", targetDir, res.Dir)
	}
	if !res.HasExistingManifest || res.ExistingPreset != "web-e2e" || res.Preset != "web-e2e" {
		t.Errorf("expected existing web-e2e manifest loaded from targetDir, got %+v", res)
	}
	if strings.Join(res.Modules, ",") != "ci-pipeline,mcp-config" {
		t.Errorf("expected attached modules [ci-pipeline,mcp-config] preserved by MultiSelect, got %v", res.Modules)
	}
	if strings.Join(res.Adapters, ",") != "agy,claude" {
		t.Errorf("expected adapters [agy,claude] preserved, got %v", res.Adapters)
	}
	if !res.DryRun {
		t.Errorf("expected DryRun=true by default when targetDir has existing .qakit.json")
	}
	if !strings.Contains(out.String(), "Update existing .qakit.json now?") {
		t.Errorf("expected existing manifest prompt in wizard output, got:\n%s", out.String())
	}
}

func TestTUILabelsDerivedFromCatalogMetadata(t *testing.T) {
	for _, p := range assets.AvailablePresets() {
		label := presetLabel(p)
		if !strings.HasPrefix(label, p+" — ") {
			t.Errorf("presetLabel(%q) = %q, want canonical description", p, label)
		}
	}
	for _, m := range assets.AvailableModules() {
		label := moduleLabel(m)
		if !strings.HasPrefix(label, m+" — ") {
			t.Errorf("moduleLabel(%q) = %q, want MODULE.md description", m, label)
		}
	}
	for _, a := range adapter.Available() {
		label := adapterLabel(a)
		if !strings.HasPrefix(label, a+" — ") {
			t.Errorf("adapterLabel(%q) = %q, want canonical description", a, label)
		}
	}
}
