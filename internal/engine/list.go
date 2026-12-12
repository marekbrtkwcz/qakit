package engine

import (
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
