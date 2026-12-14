package engine_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/adapter"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// repoFile reads a file relative to the repository root. Tests run inside their
// package directory, two levels below it.
func repoFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

var (
	changelogReleaseRe = regexp.MustCompile(`(?m)^## \[(\d+\.\d+\.\d+)\]`)
	manifestSampleRe   = regexp.MustCompile(`"qakitVersion":\s*"([^"]+)"`)
)

// latestRelease returns the newest released version from CHANGELOG.md, skipping
// the [Unreleased] section.
func latestRelease(t *testing.T) string {
	t.Helper()
	m := changelogReleaseRe.FindStringSubmatch(repoFile(t, "CHANGELOG.md"))
	if m == nil {
		t.Fatal("CHANGELOG.md: no released version heading such as '## [1.2.3] — 2026-01-01'")
	}
	return m[1]
}

// TestDocsListEveryAdapter keeps the human-facing adapter documentation in sync
// with the compiled registry: a new adapter must be documented before it ships.
func TestDocsListEveryAdapter(t *testing.T) {
	readme := repoFile(t, "README.md")
	roadmap := repoFile(t, "docs/ROADMAP.md")
	contracts := repoFile(t, "docs/CONTRACTS.md")

	var adaptersLine string
	for _, line := range strings.Split(contracts, "\n") {
		if strings.Contains(line, `"adapters":`) {
			adaptersLine = line
			break
		}
	}
	if adaptersLine == "" {
		t.Fatal("docs/CONTRACTS.md: manifest sample has no \"adapters\" field")
	}

	names := adapter.Available()
	if len(names) == 0 {
		t.Fatal("adapter.Available() returned no adapters")
	}
	for _, name := range names {
		if !strings.Contains(readme, "- `"+name+"` —") {
			t.Errorf("README.md: missing client bullet for adapter %q", name)
		}
		if !strings.Contains(roadmap, "**`"+name+"`**") {
			t.Errorf("docs/ROADMAP.md: missing adapter table row for %q", name)
		}
		if !strings.Contains(adaptersLine, `"`+name+`"`) {
			t.Errorf("docs/CONTRACTS.md: manifest sample omits adapter %q", name)
		}
	}
}

// TestManifestVersionMatchesDocs pins .qakit.json and both manifest samples in
// the docs to the newest released CHANGELOG entry, so a release cannot ship with
// stale sample manifests.
func TestManifestVersionMatchesDocs(t *testing.T) {
	version := latestRelease(t)

	m, err := manifest.Load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if m.QakitVersion != version {
		t.Errorf(".qakit.json qakitVersion = %q, newest CHANGELOG release = %q", m.QakitVersion, version)
	}

	for _, doc := range []string{"docs/CONTRACTS.md", "docs/ROADMAP.md"} {
		sample := manifestSampleRe.FindStringSubmatch(repoFile(t, doc))
		if sample == nil {
			t.Fatalf("%s: manifest sample has no qakitVersion field", doc)
		}
		if sample[1] != version {
			t.Errorf("%s: manifest sample qakitVersion = %q, newest CHANGELOG release = %q", doc, sample[1], version)
		}
	}
}

// TestRoadmapDiagramShowsLatestRelease fails when the roadmap flowchart stops
// before the current release line.
func TestRoadmapDiagramShowsLatestRelease(t *testing.T) {
	const fence = "```mermaid"
	roadmap := repoFile(t, "docs/ROADMAP.md")

	start := strings.Index(roadmap, fence)
	if start < 0 {
		t.Fatalf("docs/ROADMAP.md: no %s block", fence)
	}
	rest := roadmap[start+len(fence):]
	end := strings.Index(rest, "```")
	if end < 0 {
		t.Fatalf("docs/ROADMAP.md: unterminated %s block", fence)
	}

	version := latestRelease(t)
	minor := version[:strings.LastIndex(version, ".")]
	if !strings.Contains(rest[:end], "v"+minor) {
		t.Errorf("docs/ROADMAP.md: mermaid diagram does not mention v%s; add a release node for %s", minor, version)
	}
}
