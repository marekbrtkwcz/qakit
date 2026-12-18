package engine_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/adapter"
	"github.com/marekbrtkwcz/qakit/internal/cli"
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
	agents := repoFile(t, "AGENTS.md")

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
	// The AGENTS.md glossary enumerates the adapter layouts in backticks;
	// it drifted to 8 of 12 once, so it is pinned the same way the command
	// list is.
	var glossaryLine string
	for _, line := range strings.Split(agents, "\n") {
		if strings.Contains(line, "client-specific file layouts") {
			glossaryLine = line
			break
		}
	}
	if glossaryLine == "" {
		t.Fatal("AGENTS.md: adapter glossary has no \"client-specific file layouts\" enumeration")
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
		if !strings.Contains(glossaryLine, "`"+name+"`") {
			t.Errorf("AGENTS.md: adapter glossary omits %q", name)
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

// sectionRows extracts the table rows of a README section: every line
// starting with "| `name`" inside the given "## " heading.
func sectionRows(t *testing.T, readme, heading string) map[string]bool {
	t.Helper()
	start := strings.Index(readme, heading)
	if start < 0 {
		t.Fatalf("README.md: no %q heading", heading)
	}
	rest := readme[start:]
	end := strings.Index(rest[len(heading):], "\n## ")
	if end >= 0 {
		rest = rest[:len(heading)+end]
	}
	rows := make(map[string]bool)
	for _, line := range strings.Split(rest, "\n") {
		m := regexp.MustCompile(`^\|\s*` + "`" + `([a-z0-9-]+)` + "`" + `\s*\|`).FindStringSubmatch(line)
		if m != nil {
			rows[m[1]] = true
		}
	}
	if len(rows) == 0 {
		t.Fatalf("README.md: section %q has no %q table rows", heading, "| `name` |")
	}
	return rows
}

// requireSameSet fails with a precise diff when the documented set and the
// code set disagree, so the failure names exactly what to edit.
func requireSameSet(t *testing.T, doc, code map[string]bool, docName, codeName string) {
	t.Helper()
	for name := range code {
		if !doc[name] {
			t.Errorf("%s: %s lists %q but %s does not (add or fix the row)", docName, codeName, name, docName)
		}
	}
	for name := range doc {
		if !code[name] {
			t.Errorf("%s: %s lists %q which %s no longer ships (drop the stale row)", docName, docName, name, codeName)
		}
	}
}

// TestDocsListEveryPreset pins the README preset table to the embedded
// registry: a preset must be documented before it ships, and a removed
// preset must not leave a stale row behind.
func TestDocsListEveryPreset(t *testing.T) {
	doc := sectionRows(t, repoFile(t, "README.md"), "## 📦 Presets")
	code := make(map[string]bool)
	for _, p := range assets.AvailablePresets() {
		code[p] = true
	}
	requireSameSet(t, doc, code, "README.md preset table", "assets.AvailablePresets()")
}

// TestDocsListEveryModule pins the README module table to the embedded
// registry, the same contract TestDocsListEveryPreset holds for presets.
func TestDocsListEveryModule(t *testing.T) {
	doc := sectionRows(t, repoFile(t, "README.md"), "## 🧩 Attachable Modules")
	code := make(map[string]bool)
	for _, m := range assets.AvailableModules() {
		code[m] = true
	}
	requireSameSet(t, doc, code, "README.md module table", "assets.AvailableModules()")
}

// TestDocsListEveryCommand pins the AGENTS.md command enumeration to the
// Cobra root: a command that ships without a doc entry (or a doc entry whose
// command was removed) is exactly the drift this suite exists to catch.
func TestDocsListEveryCommand(t *testing.T) {
	agents := repoFile(t, "AGENTS.md")
	line := ""
	for _, l := range strings.Split(agents, "\n") {
		if strings.Contains(l, "Cobra commands (") {
			line = l
			break
		}
	}
	if line == "" {
		t.Fatal("AGENTS.md: no \"Cobra commands (...)\" enumeration")
	}
	open := strings.Index(line, "Cobra commands (")
	close := strings.Index(line[open:], ")")
	if close < 0 {
		t.Fatal("AGENTS.md: unterminated \"Cobra commands (...)\" enumeration")
	}
	doc := make(map[string]bool)
	for _, m := range regexp.MustCompile("`([a-z][a-z-]*)`").FindAllStringSubmatch(line[open:open+close], -1) {
		doc[m[1]] = true
	}

	code := make(map[string]bool)
	for _, c := range cli.NewRootCmd().Commands() {
		switch c.Name() {
		case "help", "completion": // cobra built-ins, never documented by hand
		default:
			code[c.Name()] = true
		}
	}
	requireSameSet(t, doc, code, "AGENTS.md command list", "cli.NewRootCmd()")
}

// TestWinresVersionMatchesChangelog pins cmd/qakit/winres/winres.json to the
// newest released CHANGELOG entry so Windows PE metadata and .syso resources
// do not drift on release bumps.
func TestWinresVersionMatchesChangelog(t *testing.T) {
	version := latestRelease(t)
	winres := repoFile(t, "cmd/qakit/winres/winres.json")
	for _, want := range []string{
		`"version": "` + version + `.0"`,
		`"file_version": "` + version + `.0"`,
		`"product_version": "` + version + `.0"`,
		`"FileVersion": "` + version + `"`,
		`"ProductVersion": "` + version + `"`,
	} {
		if !strings.Contains(winres, want) {
			t.Errorf("cmd/qakit/winres/winres.json missing %s (CHANGELOG release %s)", want, version)
		}
	}
}

// TestPluginManifestVersionsMatchChangelog pins .claude-plugin/plugin.json and
// .cursor-plugin/plugin.json to the newest released CHANGELOG entry.
func TestPluginManifestVersionsMatchChangelog(t *testing.T) {
	version := latestRelease(t)
	want := `"version": "` + version + `"`
	for _, p := range []string{".claude-plugin/plugin.json", ".cursor-plugin/plugin.json"} {
		if !strings.Contains(repoFile(t, p), want) {
			t.Errorf("%s missing %s (CHANGELOG release %s)", p, want, version)
		}
	}
}

var pinnedActionRe = regexp.MustCompile(`(?m)^\s*(?:-\s+)?uses:\s*([A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+)@([0-9a-f]{40})\b`)

// TestWorkflowActionPinsConsistent guarantees that every SHA-pinned action
// uses a single SHA across the repo's own workflows and the workflow templates
// embedded under assets/, so a template can never ship a pin that CI does not
// exercise (or one that does not exist upstream).
func TestWorkflowActionPinsConsistent(t *testing.T) {
	root := filepath.Join("..", "..")
	pins := map[string]map[string][]string{} // action -> sha -> files
	total := 0
	for _, dir := range []string{".github/workflows", "assets"} {
		err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(dir)), func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || (!strings.HasSuffix(p, ".yml") && !strings.HasSuffix(p, ".yaml")) {
				return nil
			}
			data, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			rel, _ := filepath.Rel(root, p)
			rel = filepath.ToSlash(rel)
			for _, m := range pinnedActionRe.FindAllStringSubmatch(string(data), -1) {
				if pins[m[1]] == nil {
					pins[m[1]] = map[string][]string{}
				}
				pins[m[1]][m[2]] = append(pins[m[1]][m[2]], rel)
				total++
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	if total == 0 {
		t.Fatal("found no SHA-pinned actions in .github/workflows or assets; test would pass vacuously")
	}
	for action, shas := range pins {
		if len(shas) < 2 {
			continue
		}
		var parts []string
		for sha, files := range shas {
			parts = append(parts, sha+" in "+strings.Join(files, ", "))
		}
		sort.Strings(parts)
		t.Errorf("action %s is pinned to %d different SHAs:\n  %s", action, len(shas), strings.Join(parts, "\n  "))
	}
}
