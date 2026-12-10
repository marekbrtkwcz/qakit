package doctor_test

import (
	"errors"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestRunChecksRequestedToolsAndOSHints(t *testing.T) {
	lookup := func(bin string) (string, error) {
		if bin == "git" || bin == "claude" {
			return "/usr/local/bin/" + bin, nil
		}
		return "", errors.New("not found")
	}

	results, err := doctor.Run([]string{"git", "claude", "vibe"}, "windows", lookup)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}
	if !results[0].Found || results[0].Tool.Name != "git" {
		t.Fatalf("expected git to be found, got %+v", results[0])
	}
	if !results[1].Found || results[1].Tool.Name != "claude" {
		t.Fatalf("expected claude to be found, got %+v", results[1])
	}
	if results[2].Found || results[2].InstallHint == "" {
		t.Fatalf("expected vibe to be missing with install hint, got %+v", results[2])
	}
}

func TestRunRejectsUnknownTool(t *testing.T) {
	_, err := doctor.Run([]string{"nonexistent-tool"}, "linux", nil)
	if err == nil {
		t.Fatal("expected error for unknown tool, got nil")
	}
}

func TestRunForDirPromotesPresetAndModuleRequiredTools(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.4.1",
		Preset:        "go-api",
		Modules:       []string{"mcp-config"},
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	lookup := func(bin string) (string, error) {
		return "", errors.New("missing")
	}

	results, m, err := doctor.RunForDir([]string{"git", "go", "golangci-lint", "node", "mcp"}, dir, "linux", lookup)
	if err != nil {
		t.Fatalf("RunForDir failed: %v", err)
	}
	if m == nil || m.Preset != "go-api" {
		t.Fatalf("expected loaded go-api manifest, got %+v", m)
	}

	byName := map[string]doctor.CheckResult{}
	for _, r := range results {
		byName[r.Tool.Name] = r
	}
	if byName["git"].Tool.Optional {
		t.Errorf("expected git to be required")
	}
	if byName["go"].Tool.Optional {
		t.Errorf("expected go to be required for go-api preset")
	}
	if byName["mcp"].Tool.Optional {
		t.Errorf("expected mcp to be required when mcp-config module is attached")
	}
	if !byName["node"].Tool.Optional {
		t.Errorf("expected node to remain optional for go-api preset")
	}
	if !byName["golangci-lint"].Tool.Optional {
		t.Errorf("expected golangci-lint to remain optional")
	}
}

// Regression: doctor without an explicit --check list must still promote the
// preset/module-required runtimes from optional to required.
func TestRunForDirPromotesRequiredToolsWithoutExplicitNames(t *testing.T) {
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.4.1",
		Preset:        "perf-k6",
		Modules:       []string{"mcp-config"},
		Adapters:      []string{"agy"},
		Files:         map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	lookup := func(bin string) (string, error) {
		return "", errors.New("missing")
	}

	results, _, err := doctor.RunForDir(nil, dir, "linux", lookup)
	if err != nil {
		t.Fatalf("RunForDir failed: %v", err)
	}

	byName := map[string]doctor.CheckResult{}
	for _, r := range results {
		byName[r.Tool.Name] = r
	}
	if byName["node"].Tool.Optional {
		t.Errorf("expected node to be required for perf-k6 preset")
	}
	if byName["k6"].Tool.Optional {
		t.Errorf("expected k6 to be required for perf-k6 preset")
	}
	if byName["mcp"].Tool.Optional {
		t.Errorf("expected mcp to be required when mcp-config module is attached")
	}
	if !byName["golangci-lint"].Tool.Optional {
		t.Errorf("expected golangci-lint to remain optional")
	}
}
