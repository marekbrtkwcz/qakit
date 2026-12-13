package packaging_test

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/packaging"
)

func sampleConfig(t *testing.T) packaging.Config {
	t.Helper()
	raw := strings.Join([]string{
		strings.Repeat("a", 64) + "  qakit_v0.8.0_windows_amd64.zip",
		strings.Repeat("b", 64) + "  qakit_v0.8.0_linux_amd64.tar.gz",
		strings.Repeat("c", 64) + "  qakit_v0.8.0_linux_arm64.tar.gz",
		strings.Repeat("d", 64) + "  qakit_v0.8.0_darwin_amd64.tar.gz",
		strings.Repeat("e", 64) + "  *qakit_v0.8.0_darwin_arm64.tar.gz",
	}, "\n")
	sums, err := packaging.ParseChecksums(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseChecksums failed: %v", err)
	}
	return packaging.Config{
		Tag:       "v0.8.0",
		Repo:      "marekbrtkwcz/qakit",
		Checksums: sums,
	}
}

func TestParseChecksums(t *testing.T) {
	cfg := sampleConfig(t)
	if len(cfg.Checksums) != 5 {
		t.Fatalf("expected 5 checksums, got %d", len(cfg.Checksums))
	}
	if cfg.Checksums["qakit_v0.8.0_darwin_arm64.tar.gz"] != strings.Repeat("e", 64) {
		t.Fatalf("expected binary marker '*' to be stripped from filename")
	}

	if _, err := packaging.ParseChecksums(strings.NewReader("")); err == nil {
		t.Fatal("expected error for empty checksums")
	}
	if _, err := packaging.ParseChecksums(strings.NewReader("not-hex qakit.zip")); err == nil {
		t.Fatal("expected error for invalid hex digest")
	}
}

func TestRenderHomebrewFormula(t *testing.T) {
	cfg := sampleConfig(t)
	rb, err := packaging.RenderHomebrewFormula(cfg)
	if err != nil {
		t.Fatalf("RenderHomebrewFormula failed: %v", err)
	}
	for _, want := range []string{
		"class Qakit < Formula",
		`version "0.8.0"`,
		`license "MIT"`,
		"elsif Hardware::CPU.intel? && Hardware::CPU.is_64_bit?",
		"https://github.com/marekbrtkwcz/qakit/releases/download/v0.8.0/qakit_v0.8.0_darwin_arm64.tar.gz",
		"https://github.com/marekbrtkwcz/qakit/releases/download/v0.8.0/qakit_v0.8.0_linux_amd64.tar.gz",
		`sha256 "` + strings.Repeat("e", 64) + `"`,
		`bin.install "qakit"`,
		`generate_completions_from_executable(bin/"qakit", "completion")`,
		`shell_output("#{bin}/qakit --version")`,
	} {
		if !strings.Contains(rb, want) {
			t.Errorf("Homebrew formula missing %q:\n%s", want, rb)
		}
	}
	if len(packaging.DefaultDescription) > 80 {
		t.Errorf("DefaultDescription length = %d, want <= 80 for brew audit --strict", len(packaging.DefaultDescription))
	}

	delete(cfg.Checksums, "qakit_v0.8.0_linux_arm64.tar.gz")
	if _, err := packaging.RenderHomebrewFormula(cfg); err == nil {
		t.Fatal("expected error when linux_arm64 archive is missing")
	}
}

func TestRenderScoopManifest(t *testing.T) {
	cfg := sampleConfig(t)
	data, err := packaging.RenderScoopManifest(cfg)
	if err != nil {
		t.Fatalf("RenderScoopManifest failed: %v", err)
	}

	var parsed struct {
		Version      string `json:"version"`
		Bin          string `json:"bin"`
		Checkver     string `json:"checkver"`
		Architecture map[string]struct {
			URL  string `json:"url"`
			Hash string `json:"hash"`
		} `json:"architecture"`
		Autoupdate struct {
			Architecture map[string]struct {
				URL string `json:"url"`
			} `json:"architecture"`
		} `json:"autoupdate"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("invalid Scoop JSON: %v\n%s", err, data)
	}
	if parsed.Version != "0.8.0" || parsed.Bin != "qakit.exe" || parsed.Checkver != "github" {
		t.Fatalf("unexpected Scoop metadata: %+v", parsed)
	}
	if arch := parsed.Architecture["64bit"]; arch.Hash != strings.Repeat("a", 64) || !strings.HasSuffix(arch.URL, "qakit_v0.8.0_windows_amd64.zip") {
		t.Fatalf("unexpected Scoop 64bit arch: %+v", arch)
	}
	if auto := parsed.Autoupdate.Architecture["64bit"]; !strings.Contains(auto.URL, "qakit_v$version_windows_amd64.zip") {
		t.Fatalf("unexpected Scoop autoupdate URL: %+v", auto)
	}
}

func TestRenderWingetManifestsAndWriteAll(t *testing.T) {
	cfg := sampleConfig(t)
	outDir := t.TempDir()
	if err := packaging.WriteAll(cfg, outDir); err != nil {
		t.Fatalf("WriteAll failed: %v", err)
	}

	for _, rel := range []string{
		"qakit.rb",
		"qakit.json",
		"qakit-winget-manifests.zip",
		filepath.Join("winget", "marekbrtkwcz.qakit.yaml"),
		filepath.Join("winget", "marekbrtkwcz.qakit.installer.yaml"),
		filepath.Join("winget", "marekbrtkwcz.qakit.locale.en-US.yaml"),
	} {
		if _, err := os.Stat(filepath.Join(outDir, rel)); err != nil {
			t.Errorf("missing generated artifact %s: %v", rel, err)
		}
	}

	installerYAML, err := os.ReadFile(filepath.Join(outDir, "winget", "marekbrtkwcz.qakit.installer.yaml"))
	if err != nil {
		t.Fatalf("read installer yaml: %v", err)
	}
	upperHash := strings.Repeat("A", 64)
	for _, want := range []string{
		"PackageIdentifier: marekbrtkwcz.qakit",
		"PackageVersion: 0.8.0",
		"NestedInstallerType: portable",
		"PortableCommandAlias: qakit",
		"InstallerSha256: " + upperHash,
		"ManifestVersion: 1.10.0",
	} {
		if !strings.Contains(string(installerYAML), want) {
			t.Errorf("installer yaml missing %q:\n%s", want, installerYAML)
		}
	}

	zr, err := zip.OpenReader(filepath.Join(outDir, "qakit-winget-manifests.zip"))
	if err != nil {
		t.Fatalf("open winget zip: %v", err)
	}
	t.Cleanup(func() { _ = zr.Close() })
	if len(zr.File) != 3 {
		t.Fatalf("expected 3 YAML files inside winget zip, got %d", len(zr.File))
	}
}

func TestReleaseWorkflowGeneratesAndUploadsManifests(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatalf("read release.yml: %v", err)
	}
	workflow := string(data)
	for _, want := range []string{
		"./internal/packaging/cmd/gen-manifests",
		"--bundle checksums.txt.sigstore.json",
		"dist/checksums.txt.sigstore.json",
		"dist/packaging/qakit.rb",
		"dist/packaging/qakit.json",
		"dist/packaging/qakit-winget-manifests.zip",
		"HOMEBREW_TAP_REPO",
		"SCOOP_BUCKET_REPO",
	} {
		if !strings.Contains(workflow, want) {
			t.Errorf("release.yml missing %q", want)
		}
	}

	// GitHub Actions rejects `secrets.*` in step-level `if:` expressions at workflow parse time.
	for _, line := range strings.Split(workflow, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "if:") && strings.Contains(trimmed, "secrets.") {
			t.Errorf("release.yml must not reference secrets in an if expression: %q", trimmed)
		}
	}
}
