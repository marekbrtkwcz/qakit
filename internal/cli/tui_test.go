package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/huh"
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
	k6Opts := compatibleModuleOptions("perf-k6")
	for _, opt := range k6Opts {
		if opt.Value == "ux-wcag" || opt.Value == "security-reg" {
			t.Errorf("module %q should not be offered for perf-k6", opt.Value)
		}
	}

	filtered := filterCompatibleModules("perf-k6", []string{"ux-wcag", "security-reg", "ci-pipeline", "mcp-config"})
	if strings.Join(filtered, ",") != "ci-pipeline,mcp-config" {
		t.Fatalf("unexpected filtered modules: %v", filtered)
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
