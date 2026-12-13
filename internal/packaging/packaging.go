package packaging

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// DefaultDescription is used in generated package manifests when Config.Description is empty.
	// Kept <= 80 characters to satisfy `brew audit --strict`.
	DefaultDescription = "Portable QA skills, domain presets, and AI client adapters in one Go binary"
	// DefaultLicense is used in generated package manifests when Config.License is empty.
	DefaultLicense = "MIT"
	// WingetSchemaVersion is the Winget manifest schema version emitted by RenderWingetManifests.
	WingetSchemaVersion = "1.10.0"
)

// Config configures package manager manifest generation for a single release.
type Config struct {
	Tag         string
	Repo        string
	Description string
	License     string
	Checksums   map[string]string
}

func (c Config) normalized() (Config, string, string, string, error) {
	tag := strings.TrimSpace(c.Tag)
	if tag == "" {
		return c, "", "", "", fmt.Errorf("release tag must not be empty")
	}
	if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}
	version := strings.TrimPrefix(tag, "v")
	if version == "" {
		return c, "", "", "", fmt.Errorf("invalid release tag %q", c.Tag)
	}
	repo := strings.Trim(strings.TrimSpace(c.Repo), "/")
	parts := strings.Split(repo, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return c, "", "", "", fmt.Errorf("repo must be in owner/name form, got %q", c.Repo)
	}
	if strings.TrimSpace(c.Description) == "" {
		c.Description = DefaultDescription
	}
	if strings.TrimSpace(c.License) == "" {
		c.License = DefaultLicense
	}
	return c, tag, version, parts[0], nil
}

func (c Config) lookupChecksum(archive string) (string, error) {
	sum, ok := c.Checksums[archive]
	if !ok || !isHex64(sum) {
		return "", fmt.Errorf("missing or invalid SHA-256 checksum for archive %q", archive)
	}
	return strings.ToLower(sum), nil
}

func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		if (b < '0' || b > '9') && (b < 'a' || b > 'f') && (b < 'A' || b > 'F') {
			return false
		}
	}
	return true
}

// ParseChecksums parses `sha256sum` output ("<64-hex>  <filename>") into a map.
func ParseChecksums(r io.Reader) (map[string]string, error) {
	out := make(map[string]string)
	scanner := bufio.NewScanner(r)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 || !isHex64(fields[0]) {
			return nil, fmt.Errorf("line %d: expected '<64-hex> <filename>', got %q", lineNo, line)
		}
		name := filepath.Base(strings.TrimPrefix(fields[1], "*"))
		out[name] = strings.ToLower(fields[0])
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read checksums: %w", err)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("checksums input is empty")
	}
	return out, nil
}

// RenderHomebrewFormula renders a Homebrew Ruby formula (qakit.rb) supporting macOS and Linux (amd64/arm64).
func RenderHomebrewFormula(cfg Config) (string, error) {
	cfg, tag, version, _, err := cfg.normalized()
	if err != nil {
		return "", err
	}

	archives := map[string]string{
		"darwin_arm64": fmt.Sprintf("qakit_%s_darwin_arm64.tar.gz", tag),
		"darwin_amd64": fmt.Sprintf("qakit_%s_darwin_amd64.tar.gz", tag),
		"linux_arm64":  fmt.Sprintf("qakit_%s_linux_arm64.tar.gz", tag),
		"linux_amd64":  fmt.Sprintf("qakit_%s_linux_amd64.tar.gz", tag),
	}
	sums := make(map[string]string, len(archives))
	for k, name := range archives {
		sum, err := cfg.lookupChecksum(name)
		if err != nil {
			return "", err
		}
		sums[k] = sum
	}

	baseURL := fmt.Sprintf("https://github.com/%s/releases/download/%s", cfg.Repo, tag)
	homepage := fmt.Sprintf("https://github.com/%s", cfg.Repo)

	var b strings.Builder
	fmt.Fprintf(&b, "class Qakit < Formula\n")
	fmt.Fprintf(&b, "  desc %q\n", cfg.Description)
	fmt.Fprintf(&b, "  homepage %q\n", homepage)
	fmt.Fprintf(&b, "  version %q\n", version)
	fmt.Fprintf(&b, "  license %q\n\n", cfg.License)

	fmt.Fprintf(&b, "  on_macos do\n")
	fmt.Fprintf(&b, "    if Hardware::CPU.arm?\n")
	fmt.Fprintf(&b, "      url %q\n", baseURL+"/"+archives["darwin_arm64"])
	fmt.Fprintf(&b, "      sha256 %q\n", sums["darwin_arm64"])
	fmt.Fprintf(&b, "    else\n")
	fmt.Fprintf(&b, "      url %q\n", baseURL+"/"+archives["darwin_amd64"])
	fmt.Fprintf(&b, "      sha256 %q\n", sums["darwin_amd64"])
	fmt.Fprintf(&b, "    end\n")
	fmt.Fprintf(&b, "  end\n\n")

	fmt.Fprintf(&b, "  on_linux do\n")
	fmt.Fprintf(&b, "    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?\n")
	fmt.Fprintf(&b, "      url %q\n", baseURL+"/"+archives["linux_arm64"])
	fmt.Fprintf(&b, "      sha256 %q\n", sums["linux_arm64"])
	fmt.Fprintf(&b, "    elsif Hardware::CPU.intel? && Hardware::CPU.is_64_bit?\n")
	fmt.Fprintf(&b, "      url %q\n", baseURL+"/"+archives["linux_amd64"])
	fmt.Fprintf(&b, "      sha256 %q\n", sums["linux_amd64"])
	fmt.Fprintf(&b, "    end\n")
	fmt.Fprintf(&b, "  end\n\n")

	fmt.Fprintf(&b, "  def install\n")
	fmt.Fprintf(&b, "    bin.install \"qakit\"\n")
	fmt.Fprintf(&b, "    generate_completions_from_executable(bin/\"qakit\", \"completion\")\n")
	fmt.Fprintf(&b, "  end\n\n")

	fmt.Fprintf(&b, "  test do\n")
	fmt.Fprintf(&b, "    assert_match version.to_s, shell_output(\"#{bin}/qakit --version\")\n")
	fmt.Fprintf(&b, "  end\n")
	fmt.Fprintf(&b, "end\n")

	return b.String(), nil
}

type scoopManifest struct {
	Version      string               `json:"version"`
	Description  string               `json:"description"`
	Homepage     string               `json:"homepage"`
	License      string               `json:"license"`
	Architecture map[string]scoopArch `json:"architecture"`
	Bin          string               `json:"bin"`
	Checkver     string               `json:"checkver"`
	Autoupdate   scoopAutoupdate      `json:"autoupdate"`
}

type scoopArch struct {
	URL  string `json:"url"`
	Hash string `json:"hash"`
}

type scoopAutoupdate struct {
	Architecture map[string]scoopURLOnly `json:"architecture"`
	Hash         *scoopAutoupdateHash    `json:"hash,omitempty"`
}

type scoopAutoupdateHash struct {
	URL string `json:"url"`
}

type scoopURLOnly struct {
	URL string `json:"url"`
}

// RenderScoopManifest renders a Scoop bucket manifest (qakit.json) for Windows amd64.
func RenderScoopManifest(cfg Config) ([]byte, error) {
	cfg, tag, version, _, err := cfg.normalized()
	if err != nil {
		return nil, err
	}

	archive := fmt.Sprintf("qakit_%s_windows_amd64.zip", tag)
	sum, err := cfg.lookupChecksum(archive)
	if err != nil {
		return nil, err
	}

	homepage := fmt.Sprintf("https://github.com/%s", cfg.Repo)
	doc := scoopManifest{
		Version:     version,
		Description: cfg.Description,
		Homepage:    homepage,
		License:     cfg.License,
		Architecture: map[string]scoopArch{
			"64bit": {
				URL:  fmt.Sprintf("%s/releases/download/%s/%s", homepage, tag, archive),
				Hash: sum,
			},
		},
		Bin:      "qakit.exe",
		Checkver: "github",
		Autoupdate: scoopAutoupdate{
			Architecture: map[string]scoopURLOnly{
				"64bit": {
					URL: fmt.Sprintf("%s/releases/download/v$version/qakit_v$version_windows_amd64.zip", homepage),
				},
			},
			Hash: &scoopAutoupdateHash{
				URL: "$baseurl/checksums.txt",
			},
		},
	}

	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal scoop manifest: %w", err)
	}
	return append(data, '\n'), nil
}

// RenderWingetManifests renders the multi-file Winget manifest set (Schema 1.10.0) for Windows x64.
func RenderWingetManifests(cfg Config) (map[string]string, error) {
	cfg, tag, version, owner, err := cfg.normalized()
	if err != nil {
		return nil, err
	}

	pkgID := owner + ".qakit"
	archive := fmt.Sprintf("qakit_%s_windows_amd64.zip", tag)
	sum, err := cfg.lookupChecksum(archive)
	if err != nil {
		return nil, err
	}

	homepage := fmt.Sprintf("https://github.com/%s", cfg.Repo)
	installerURL := fmt.Sprintf("%s/releases/download/%s/%s", homepage, tag, archive)
	releaseNotesURL := fmt.Sprintf("%s/releases/tag/%s", homepage, tag)

	versionYAML := fmt.Sprintf(`PackageIdentifier: %s
PackageVersion: %s
DefaultLocale: en-US
ManifestType: version
ManifestVersion: %s
`, pkgID, version, WingetSchemaVersion)

	installerYAML := fmt.Sprintf(`PackageIdentifier: %s
PackageVersion: %s
InstallerType: zip
NestedInstallerType: portable
NestedInstallerFiles:
  - RelativeFilePath: qakit.exe
    PortableCommandAlias: qakit
Installers:
  - Architecture: x64
    InstallerUrl: %s
    InstallerSha256: %s
ManifestType: installer
ManifestVersion: %s
`, pkgID, version, installerURL, strings.ToUpper(sum), WingetSchemaVersion)

	localeYAML := fmt.Sprintf(`PackageIdentifier: %s
PackageVersion: %s
PackageLocale: en-US
Publisher: %q
PackageName: qakit
License: %q
ShortDescription: %q
PackageUrl: %s
ReleaseNotesUrl: %s
ManifestType: defaultLocale
ManifestVersion: %s
`, pkgID, version, owner, cfg.License, cfg.Description, homepage, releaseNotesURL, WingetSchemaVersion)

	return map[string]string{
		pkgID + ".yaml":              versionYAML,
		pkgID + ".installer.yaml":    installerYAML,
		pkgID + ".locale.en-US.yaml": localeYAML,
	}, nil
}

// WriteAll writes qakit.rb, qakit.json, winget/*.yaml, and qakit-winget-manifests.zip to outDir.
func WriteAll(cfg Config, outDir string) error {
	rb, err := RenderHomebrewFormula(cfg)
	if err != nil {
		return fmt.Errorf("render homebrew formula: %w", err)
	}
	scoop, err := RenderScoopManifest(cfg)
	if err != nil {
		return fmt.Errorf("render scoop manifest: %w", err)
	}
	wingetFiles, err := RenderWingetManifests(cfg)
	if err != nil {
		return fmt.Errorf("render winget manifests: %w", err)
	}

	wingetDir := filepath.Join(outDir, "winget")
	if err := os.MkdirAll(wingetDir, 0o755); err != nil {
		return fmt.Errorf("create output dir %s: %w", wingetDir, err)
	}

	if err := os.WriteFile(filepath.Join(outDir, "qakit.rb"), []byte(rb), 0o644); err != nil {
		return fmt.Errorf("write qakit.rb: %w", err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "qakit.json"), scoop, 0o644); err != nil {
		return fmt.Errorf("write qakit.json: %w", err)
	}

	names := make([]string, 0, len(wingetFiles))
	for name, content := range wingetFiles {
		names = append(names, name)
		if err := os.WriteFile(filepath.Join(wingetDir, name), []byte(content), 0o644); err != nil {
			return fmt.Errorf("write winget manifest %s: %w", name, err)
		}
	}
	sort.Strings(names)

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			return fmt.Errorf("create zip entry %s: %w", name, err)
		}
		if _, err := io.WriteString(w, wingetFiles[name]); err != nil {
			return fmt.Errorf("write zip entry %s: %w", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("close winget zip: %w", err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "qakit-winget-manifests.zip"), zipBuf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write qakit-winget-manifests.zip: %w", err)
	}
	return nil
}
