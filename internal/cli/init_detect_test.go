package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func writeInitFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// `qakit init` on a fresh repository proposes the preset its stack files point
// at, prints the evidence, and says how to override the choice.
func TestCLIInitDetectsPresetFromStack(t *testing.T) {
	dir := t.TempDir()
	writeInitFile(t, dir, "package.json", `{"devDependencies":{"@playwright/test":"^1.45.0"}}`)
	writeInitFile(t, dir, "playwright.config.ts", "export default {};\n")

	out, _, err := runCLI("init", "--dir", dir, "--plain", "--dry-run")
	if err != nil {
		t.Fatalf("init failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "preset=web-e2e") {
		t.Fatalf("expected the detected web-e2e preset, got:\n%s", out)
	}
	if !strings.Contains(out, "detected web-e2e from playwright.config.ts") {
		t.Fatalf("expected the detection evidence, got:\n%s", out)
	}
	if !strings.Contains(out, "--no-detect") {
		t.Fatalf("expected the override hint, got:\n%s", out)
	}

	// --no-detect restores the historical ai-overlay default.
	out, _, err = runCLI("init", "--dir", dir, "--plain", "--dry-run", "--no-detect")
	if err != nil {
		t.Fatalf("init --no-detect failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "preset=ai-overlay") || strings.Contains(out, "detected ") {
		t.Fatalf("expected the ai-overlay fallback without a detection line, got:\n%s", out)
	}

	// An explicit preset wins and is not reported as detected.
	out, _, err = runCLI("init", "--dir", dir, "--plain", "--dry-run", "--preset", "vitest")
	if err != nil {
		t.Fatalf("init --preset failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "preset=vitest") || strings.Contains(out, "detected ") {
		t.Fatalf("expected the explicit preset without detection, got:\n%s", out)
	}
}

// The detection is machine-readable too: JSON consumers see which preset was
// chosen and why.
func TestCLIInitDetectedPresetInJSON(t *testing.T) {
	dir := t.TempDir()
	writeInitFile(t, dir, "go.mod", "module example.com/acme\n\ngo 1.24\n")

	out, _, err := runCLI("init", "--dir", dir, "--json", "--dry-run")
	if err != nil {
		t.Fatalf("init --json failed: %v\n%s", err, out)
	}
	var res engine.InitResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("unmarshal init JSON: %v\nraw:\n%s", err, out)
	}
	if res.Preset != "go-api" || !res.Detected || res.Detection == nil {
		t.Fatalf("expected a detected go-api preset, got %+v", res)
	}
	if res.Detection.Preset != "go-api" || len(res.Detection.Signals) == 0 {
		t.Fatalf("expected the detection payload with signals, got %+v", res.Detection)
	}
}
