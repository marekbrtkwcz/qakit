package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitInstallFlagRunsNPMInstallForJSPreset(t *testing.T) {
	dir := t.TempDir()

	origNPM := runNPMInstall
	origPW := runPlaywrightInstall
	t.Cleanup(func() {
		runNPMInstall = origNPM
		runPlaywrightInstall = origPW
	})

	var steps []string
	runNPMInstall = func(targetDir string, stdout, stderr io.Writer) error {
		if targetDir != dir {
			t.Fatalf("npm targetDir = %q, want %q", targetDir, dir)
		}
		steps = append(steps, "npm")
		return nil
	}
	runPlaywrightInstall = func(targetDir string, stdout, stderr io.Writer) error {
		if targetDir != dir {
			t.Fatalf("playwright targetDir = %q, want %q", targetDir, dir)
		}
		steps = append(steps, "playwright")
		return nil
	}

	var stdout, stderr bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"init", "--preset", "web-e2e", "--adapters", "agy", "--dir", dir, "--install", "--plain"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("init --install failed: %v", err)
	}
	if strings.Join(steps, ",") != "npm,playwright" {
		t.Fatalf("expected [npm playwright] in order, got %v", steps)
	}
	out := stdout.String()
	for _, want := range []string{"Dependencies installed.", "Playwright Chromium installed.", "Next: npm run menu"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output:\n%s", want, out)
		}
	}
}

func TestInitInstallFlagSkippedOnDryRunAndNonJSPreset(t *testing.T) {
	origNPM := runNPMInstall
	origPW := runPlaywrightInstall
	t.Cleanup(func() {
		runNPMInstall = origNPM
		runPlaywrightInstall = origPW
	})

	var npmCalls, pwCalls int
	runNPMInstall = func(string, io.Writer, io.Writer) error {
		npmCalls++
		return nil
	}
	runPlaywrightInstall = func(string, io.Writer, io.Writer) error {
		pwCalls++
		return nil
	}

	for _, tc := range []struct {
		name    string
		args    []string
		wantNPM int
		wantPW  int
	}{
		{
			name: "dry-run with --install",
			args: []string{"init", "--preset", "web-e2e", "--adapters", "agy", "--install", "--dry-run", "--plain"},
		},
		{
			name: "non-JS preset with --install",
			args: []string{"init", "--preset", "ai-overlay", "--adapters", "agy", "--install", "--plain"},
		},
		{
			name: "JS preset without --install",
			args: []string{"init", "--preset", "web-e2e", "--adapters", "agy", "--plain"},
		},
		{
			name:    "vitest with --install runs npm only",
			args:    []string{"init", "--preset", "vitest", "--adapters", "agy", "--install", "--plain"},
			wantNPM: 1,
			wantPW:  0,
		},
		{
			name:    "web-scraping with --install runs npm and playwright",
			args:    []string{"init", "--preset", "web-scraping", "--adapters", "agy", "--install", "--plain"},
			wantNPM: 1,
			wantPW:  1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			npmCalls, pwCalls = 0, 0
			dir := t.TempDir()
			var stdout, stderr bytes.Buffer
			cmd := NewRootCmd()
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			cmd.SetArgs(append(tc.args, "--dir", dir))
			if err := cmd.Execute(); err != nil {
				t.Fatalf("execute failed: %v", err)
			}
			if npmCalls != tc.wantNPM || pwCalls != tc.wantPW {
				t.Fatalf("got npmCalls=%d pwCalls=%d, want npm=%d pw=%d", npmCalls, pwCalls, tc.wantNPM, tc.wantPW)
			}
		})
	}
}

func TestInitInstallFlagInJSONModeKeepsStdoutValidJSON(t *testing.T) {
	dir := t.TempDir()

	origNPM := runNPMInstall
	origPW := runPlaywrightInstall
	t.Cleanup(func() {
		runNPMInstall = origNPM
		runPlaywrightInstall = origPW
	})

	var npmToStderr, pwToStderr bool
	runNPMInstall = func(targetDir string, stdout, stderr io.Writer) error {
		_, _ = io.WriteString(stdout, "added 10 packages\n")
		npmToStderr = stdout == stderr
		return nil
	}
	runPlaywrightInstall = func(targetDir string, stdout, stderr io.Writer) error {
		_, _ = io.WriteString(stdout, "downloaded chromium\n")
		pwToStderr = stdout == stderr
		return nil
	}

	var stdout, stderr bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"init", "--preset", "web-e2e", "--adapters", "agy", "--dir", dir, "--install", "--json"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("init --install --json failed: %v", err)
	}
	if !npmToStderr || !pwToStderr {
		t.Errorf("expected npm and playwright output routed to stderr in --json mode (npm=%v, pw=%v)", npmToStderr, pwToStderr)
	}
	var parsed map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("stdout must remain valid JSON, got error %v:\n%s", err, stdout.String())
	}
	if !strings.Contains(stderr.String(), "added 10 packages") || !strings.Contains(stderr.String(), "downloaded chromium") {
		t.Errorf("expected npm and playwright output on stderr, got %q", stderr.String())
	}
}

func TestInitInstallFlagPropagatesError(t *testing.T) {
	origNPM := runNPMInstall
	origPW := runPlaywrightInstall
	t.Cleanup(func() {
		runNPMInstall = origNPM
		runPlaywrightInstall = origPW
	})

	t.Run("npm failure", func(t *testing.T) {
		dir := t.TempDir()
		runNPMInstall = func(string, io.Writer, io.Writer) error {
			return errors.New("npm failed")
		}
		runPlaywrightInstall = func(string, io.Writer, io.Writer) error {
			t.Fatal("runPlaywrightInstall must not run after npm install failure")
			return nil
		}
		var stdout, stderr bytes.Buffer
		cmd := NewRootCmd()
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		cmd.SetArgs([]string{"init", "--preset", "web-e2e", "--adapters", "agy", "--dir", dir, "--install", "--plain"})
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "npm failed") {
			t.Fatalf("expected npm failed error, got %v", err)
		}
	})

	t.Run("playwright failure", func(t *testing.T) {
		dir := t.TempDir()
		runNPMInstall = func(string, io.Writer, io.Writer) error {
			return nil
		}
		runPlaywrightInstall = func(string, io.Writer, io.Writer) error {
			return errors.New("playwright install failed")
		}
		var stdout, stderr bytes.Buffer
		cmd := NewRootCmd()
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		cmd.SetArgs([]string{"init", "--preset", "web-e2e", "--adapters", "agy", "--dir", dir, "--install", "--plain"})
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "playwright install failed") {
			t.Fatalf("expected playwright install failed error, got %v", err)
		}
	})
}

func TestRunInitWizardDefaultsInstallDepsToTrueForFreshJSPreset(t *testing.T) {
	origAccessible := wizardAccessible
	t.Cleanup(func() { wizardAccessible = origAccessible })
	wizardAccessible = true

	// Fresh web-e2e directory (detected via playwright.config.ts):
	// Step 1: dir -> Step 2: preset -> Step 3a: modules -> Step 3b: adapters -> Step 3c: Apply -> Step 4: Run npm install and install Playwright Chromium? (default Yes).
	jsDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(jsDir, "playwright.config.ts"), []byte("export default {};\n"), 0o644); err != nil {
		t.Fatalf("write playwright.config.ts: %v", err)
	}
	var jsOut bytes.Buffer
	jsRes, err := defaultRunInitWizard(strings.NewReader(jsDir+"\n\n\n\n\n\n"), &jsOut, initWizardResult{
		Dir: ".",
	})
	if err != nil {
		t.Fatalf("defaultRunInitWizard(web-e2e) failed: %v\noutput:\n%s", err, jsOut.String())
	}
	if jsRes.DryRun || !jsRes.InstallDeps {
		t.Fatalf("expected DryRun=false and InstallDeps=true by default for fresh web-e2e, got %+v", jsRes)
	}
	if !strings.Contains(jsOut.String(), "Run npm install and install Playwright Chromium now?") {
		t.Errorf("expected Playwright Chromium install prompt in wizard output:\n%s", jsOut.String())
	}

	// Fresh non-JS directory (defaults to ai-overlay): Step 4 must not appear.
	plainDir := t.TempDir()
	var plainOut bytes.Buffer
	plainRes, err := defaultRunInitWizard(strings.NewReader(plainDir+"\n\n\n\n\n"), &plainOut, initWizardResult{
		Dir: ".",
	})
	if err != nil {
		t.Fatalf("defaultRunInitWizard(ai-overlay) failed: %v\noutput:\n%s", err, plainOut.String())
	}
	if plainRes.InstallDeps {
		t.Fatalf("expected InstallDeps=false for non-JS preset, got %+v", plainRes)
	}
	if strings.Contains(plainOut.String(), "Run npm install") {
		t.Errorf("did not expect npm install prompt for ai-overlay:\n%s", plainOut.String())
	}
}
