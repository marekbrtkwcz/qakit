package engine

import (
	"io/fs"
	"sort"
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/adapter"
	"github.com/marekbrtkwcz/qakit/internal/doctor"
)

// PresetInfo describes an embedded preset for catalog display and JSON/MCP output.
type PresetInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// AdapterInfo describes a supported AI client adapter.
type AdapterInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ModuleCatalogEntry describes an attachable module and its preset compatibility.
type ModuleCatalogEntry struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Presets     []string `json:"presets,omitempty"`
}

// ListResult holds the full catalog of embedded presets, modules, and adapters.
type ListResult struct {
	Presets  []PresetInfo         `json:"presets"`
	Modules  []ModuleCatalogEntry `json:"modules"`
	Adapters []AdapterInfo        `json:"adapters"`
}

// VerbosePresetInfo extends PresetInfo with the files a preset installs.
type VerbosePresetInfo struct {
	PresetInfo
	Files    []string `json:"files,omitempty"`
	Skills   []string `json:"skills,omitempty"`
	Requires []string `json:"requires,omitempty"`
	// MinVersions overrides a required tool's default minimum version
	// (e.g. api-only needs node 23.6).
	MinVersions map[string]string `json:"minVersions,omitempty"`
}

// VerboseModuleInfo extends ModuleCatalogEntry with what a module installs,
// classified the way the bundle loader merges it: skills/ and agents/ become
// managed skills and agent roles, managed/ files are qakit-managed, files/
// are repository-owned starters. Paths are repo-relative destinations; a
// preset-specific file is suffixed with its preset, e.g. "tests/a.ts (web-e2e)".
type VerboseModuleInfo struct {
	ModuleCatalogEntry
	Skills         []string `json:"skills,omitempty"`
	Agents         []string `json:"agents,omitempty"`
	ManagedFiles   []string `json:"managedFiles,omitempty"`
	UnmanagedFiles []string `json:"unmanagedFiles,omitempty"`
}

// ListVerboseResult is the verbose catalog returned by ListVerbose.
type ListVerboseResult struct {
	Presets  []VerbosePresetInfo `json:"presets"`
	Modules  []VerboseModuleInfo `json:"modules"`
	Adapters []AdapterInfo       `json:"adapters"`
}

// List returns the catalog of available presets, attachable modules, and AI client adapters.
func List() (ListResult, error) {
	presetNames := assets.AvailablePresets()
	presets := make([]PresetInfo, 0, len(presetNames))
	for _, p := range presetNames {
		presets = append(presets, PresetInfo{
			Name:        p,
			Description: presetDescription(p),
		})
	}

	modNames := assets.AvailableModules()
	modules := make([]ModuleCatalogEntry, 0, len(modNames))
	for _, m := range modNames {
		info, err := assets.LoadModuleInfo(m)
		if err != nil {
			return ListResult{}, err
		}
		modules = append(modules, ModuleCatalogEntry{
			Name:        info.Name,
			Description: info.Description,
			Presets:     info.Presets,
		})
	}

	adapterNames := adapter.Available()
	adapters := make([]AdapterInfo, 0, len(adapterNames))
	for _, a := range adapterNames {
		adapters = append(adapters, AdapterInfo{
			Name:        a,
			Description: adapterDescription(a),
		})
	}

	return ListResult{
		Presets:  presets,
		Modules:  modules,
		Adapters: adapters,
	}, nil
}

// ListVerbose returns the catalog with per-preset and per-module file lists,
// skills, and runtime requirements — for `qakit list --verbose`.
func ListVerbose() (ListVerboseResult, error) {
	base, err := List()
	if err != nil {
		return ListVerboseResult{}, err
	}

	res := ListVerboseResult{Adapters: base.Adapters}

	for _, p := range base.Presets {
		vp := VerbosePresetInfo{PresetInfo: p}
		vp.Files = presetFiles(p.Name)
		vp.Skills = presetSkills(p.Name)
		vp.Requires, vp.MinVersions = doctor.RequiredToolsForPreset(p.Name)
		res.Presets = append(res.Presets, vp)
	}

	for _, m := range base.Modules {
		vm := VerboseModuleInfo{ModuleCatalogEntry: m}
		classifyModuleContent(&vm)
		res.Modules = append(res.Modules, vm)
	}

	return res, nil
}

// presetFiles lists the starter file paths a preset installs (best-effort:
// reads the embedded preset directory tree, normalizing files/ and .tmpl).
func presetFiles(preset string) []string {
	raw := embeddedFileList("presets/" + preset)
	out := make([]string, 0, len(raw))
	for _, rel := range raw {
		if strings.HasPrefix(rel, "skills/") {
			continue
		}
		rel = strings.TrimPrefix(rel, "files/")
		rel = strings.TrimSuffix(rel, ".tmpl")
		out = append(out, rel)
	}
	sort.Strings(out)
	return out
}

// presetSkills lists the skill names a preset bundles.
func presetSkills(preset string) []string {
	skills := embeddedFileList("presets/" + preset + "/skills")
	seen := make(map[string]bool, len(skills))
	for _, s := range skills {
		// skills/<name>/SKILL.md -> <name>
		parts := strings.Split(s, "/")
		if len(parts) >= 2 {
			seen[parts[0]] = true
		}
	}
	return sortedKeys(seen)
}

// classifyModuleContent fills a module's skills, agents, and managed and
// unmanaged files from its embedded tree, mirroring assets.mergeLayer for the
// module root and every presets/<name>/ override layer. MODULE.md and other
// metadata outside those four folders are not installed and are skipped.
func classifyModuleContent(vm *VerboseModuleInfo) {
	skills, agents := map[string]bool{}, map[string]bool{}
	for _, rel := range embeddedFileList("modules/" + vm.Name) {
		parts := strings.Split(rel, "/")
		suffix := ""
		if len(parts) > 2 && parts[0] == "presets" {
			suffix = " (" + parts[1] + ")"
			parts = parts[2:]
		}
		if len(parts) < 2 {
			continue
		}
		dest := strings.Join(parts[1:], "/")
		switch parts[0] {
		case "skills":
			skills[parts[1]] = true
		case "agents":
			agents[strings.TrimSuffix(parts[1], ".md")] = true
		case "managed":
			vm.ManagedFiles = append(vm.ManagedFiles, dest+suffix)
		case "files":
			vm.UnmanagedFiles = append(vm.UnmanagedFiles, dest+suffix)
		}
	}
	vm.Skills = sortedKeys(skills)
	vm.Agents = sortedKeys(agents)
	sort.Strings(vm.ManagedFiles)
	sort.Strings(vm.UnmanagedFiles)
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// embeddedFileList walks an embedded FS subtree and returns slash-separated
// relative paths of all regular files.
func embeddedFileList(root string) []string {
	var out []string
	walkEmbedded(root, func(rel string) {
		out = append(out, rel)
	})
	sort.Strings(out)
	return out
}

func walkEmbedded(root string, fn func(rel string)) {
	walkFS(assets.FS, root, func(p string) {
		rel, err := stripPrefix(p, root)
		if err != nil {
			return
		}
		fn(rel)
	})
}

// walkFS walks an fs.FS subtree, calling fn for each regular file with its
// full path (including root).
func walkFS(fsys fs.FS, root string, fn func(path string)) {
	_ = fs.WalkDir(fsys, root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable entries
		}
		if d.IsDir() {
			return nil
		}
		fn(path)
		return nil
	})
}

// stripPrefix removes the root prefix from p, returning a slash-separated
// relative path.
func stripPrefix(p, root string) (string, error) {
	rel := strings.TrimPrefix(p, root)
	rel = strings.TrimPrefix(rel, "/")
	return rel, nil
}

func presetDescription(name string) string {
	switch name {
	case "ai-overlay":
		return "Portable QA skills, 4 pipeline roles & local AGENTS.md overlay"
	case "api-only":
		return "Lightweight Node.js + TypeScript + Zod API & contract testing scaffold"
	case "java-junit":
		return "Java 17+ JUnit 5 + REST Assured contract testing scaffold (Maven; Gradle alternative in the skill)"
	case "java-playwright":
		return "Java 17+ JUnit 5 + Playwright Java E2E scaffold (Page Objects, BrowserContext isolation, deterministic in-process stub)"
	case "dotnet-playwright":
		return ".NET 8 xUnit + Playwright .NET E2E scaffold (Page Objects, deterministic in-process stub page)"
	case "python-playwright":
		return "Python 3.11+ pytest + pytest-playwright E2E scaffold (ruff + mypy gates, deterministic stub page)"
	case "go-api":
		return "Go Web API + net/http/httptest contract testing scaffold (zero external deps)"
	case "llm-evals":
		return "Deterministic + calibrated rubric evaluation suite for prompts, agents & RAG"
	case "mobile-e2e":
		return "Appium/WebdriverIO + Maestro mobile E2E scaffold (Screen Objects, accessibility-id locators, Maestro YAML flows)"
	case "pact":
		return "Consumer-Driven Contract Testing (Pact V3 + Vitest + provider verification)"
	case "perf-k6":
		return "Grafana k6 + TypeScript scenario with switchable profiles (smoke/load/stress/spike/soak)"
	case "python-pytest":
		return "Python 3.11+ pytest + Ruff + mypy (strict) + httpx API & contract testing scaffold"
	case "qa-tooling":
		return "Internal QA CLI & test-harness scaffold (flag-first, --json, Zod & Vitest)"
	case "vitest":
		return "Vitest + TypeScript + Biome unit & integration testing scaffold"
	case "web-e2e":
		return "Playwright E2E with 3-layer API client, Page Objects & Zod contracts"
	case "web-scraping":
		return "Ethical, deterministic data extraction (Cheerio + Playwright + Zod + robots.txt + offline HTML fixture tests)"
	default:
		return name
	}
}

func adapterDescription(name string) string {
	switch name {
	case "agy":
		return "Google Antigravity (AGENTS.md, .agents/skills/)"
	case "aider":
		return "Aider (AGENTS.md, CONVENTIONS.md, .aider.conf.yml read list)"
	case "claude":
		return "Claude Code (CLAUDE.md, .claude/skills/, .claude/agents/)"
	case "cline":
		return "Cline (AGENTS.md, .agents/skills/; .clinerules/ stays untouched)"
	case "codex":
		return "OpenAI Codex CLI (AGENTS.md, .agents/skills/)"
	case "copilot":
		return "GitHub Copilot (.github/copilot-instructions.md, .github/agents/, .agents/skills/)"
	case "cursor":
		return "Cursor (AGENTS.md, .agents/skills/, .cursor/agents/)"
	case "gemini":
		return "Gemini CLI (GEMINI.md, .agents/skills/)"
	case "opencode":
		return "OpenCode (AGENTS.md, .opencode/skills/, .opencode/agents/)"
	case "vibe":
		return "Mistral Vibe CLI (.vibe/agents/, .vibe/prompts/)"
	case "windsurf":
		return "Windsurf (AGENTS.md, .agents/skills/)"
	case "zed":
		return "Zed (AGENTS.md, .agents/skills/)"
	default:
		return name
	}
}
