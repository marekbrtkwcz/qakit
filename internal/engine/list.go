package engine

import (
	"io/fs"
	"sort"
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/adapter"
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
}

// VerboseModuleInfo extends ModuleCatalogEntry with the files a module adds.
type VerboseModuleInfo struct {
	ModuleCatalogEntry
	Files          []string `json:"files,omitempty"`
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
		vp.Requires = presetRequires(p.Name)
		res.Presets = append(res.Presets, vp)
	}

	for _, m := range base.Modules {
		vm := VerboseModuleInfo{ModuleCatalogEntry: m}
		vm.ManagedFiles, vm.UnmanagedFiles = moduleFiles(m.Name)
		vm.Files = append(vm.Files, vm.ManagedFiles...)
		vm.Files = append(vm.Files, vm.UnmanagedFiles...)
		sort.Strings(vm.Files)
		res.Modules = append(res.Modules, vm)
	}

	return res, nil
}

// presetFiles lists the starter file paths a preset installs (best-effort:
// reads the embedded preset directory tree).
func presetFiles(preset string) []string {
	return embeddedFileList("presets/" + preset)
}

// presetSkills lists the skill names a preset bundles.
func presetSkills(preset string) []string {
	skills := embeddedFileList("presets/" + preset + "/skills")
	out := make([]string, 0, len(skills))
	for _, s := range skills {
		// skills/<name>/SKILL.md -> <name>
		parts := strings.Split(s, "/")
		if len(parts) >= 2 {
			out = append(out, parts[0])
		}
	}
	sort.Strings(out)
	return out
}

// presetRequires returns the runtime tool names a preset needs, matching the
// same mapping doctor.requiredToolsForManifest uses (single source of truth
// would create an import cycle: doctor imports manifest, engine imports doctor).
func presetRequires(preset string) []string {
	switch preset {
	case "web-e2e", "vitest", "pact", "llm-evals", "qa-tooling", "api-only":
		return []string{"git", "node"}
	case "perf-k6":
		return []string{"git", "k6", "node"}
	case "go-api":
		return []string{"git", "go"}
	case "python-pytest":
		return []string{"git", "python"}
	default:
		return []string{"git"}
	}
}

// moduleFiles returns (managed, unmanaged) file lists for an attachable module.
// Managed files live under managed/; everything else (files/, skills/, agents/,
// presets/) is repository-owned/unmanaged.
func moduleFiles(module string) (managed, unmanaged []string) {
	managed = embeddedFileList("modules/" + module + "/managed")
	root := "modules/" + module
	all := embeddedFileList(root)
	managedSet := make(map[string]bool, len(managed))
	for _, f := range managed {
		managedSet["managed/"+f] = true
	}
	for _, f := range all {
		if !managedSet[f] {
			unmanaged = append(unmanaged, f)
		}
	}
	return managed, unmanaged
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
	case "go-api":
		return "Go Web API + net/http/httptest contract testing scaffold (zero external deps)"
	case "llm-evals":
		return "Deterministic + calibrated rubric evaluation suite for prompts, agents & RAG"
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
	default:
		return name
	}
}

func adapterDescription(name string) string {
	switch name {
	case "agy":
		return "Google Antigravity (AGENTS.md, .agents/skills/)"
	case "claude":
		return "Claude Code (CLAUDE.md, .claude/skills/, .claude/agents/)"
	case "codex":
		return "OpenAI Codex CLI (AGENTS.md, .agents/skills/)"
	case "copilot":
		return "GitHub Copilot (.github/copilot-instructions.md, .github/agents/, .agents/skills/)"
	case "gemini":
		return "Gemini CLI (GEMINI.md, .agents/skills/)"
	case "vibe":
		return "Mistral Vibe CLI (.vibe/agents/, .vibe/prompts/)"
	default:
		return name
	}
}
