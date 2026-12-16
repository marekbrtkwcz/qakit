package engine

import (
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
)

// ModuleSuggestion pairs an attachable module with the repository evidence
// that triggered the suggestion. Suggestions are advisory only: init never
// attaches a module implicitly.
type ModuleSuggestion struct {
	Module string `json:"module"`
	Reason string `json:"reason"`
}

// openapiSpecs lists the OpenAPI specification filenames checked at the
// repository root.
var openapiSpecs = []string{"openapi.yaml", "openapi.yml", "openapi.json"}

// mutationRunners are package.json dependencies that imply the mutation
// module's runner is already in use.
var mutationRunners = []string{"stryker", "@stryker-mutator/core", "mutmut", "gremlins"}

// SuggestModules proposes attachable modules for dir based on repository
// markers, filtered to modules compatible with preset (empty preset skips the
// compatibility filter). It never fails and never walks node_modules.
func SuggestModules(dir, preset string) []ModuleSuggestion {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	var out []ModuleSuggestion
	add := func(module, reason string) {
		info, err := assets.LoadModuleInfo(module)
		if err != nil {
			return
		}
		if preset != "" && !info.SupportsPreset(preset) {
			return
		}
		for _, s := range out {
			if s.Module == module {
				return
			}
		}
		out = append(out, ModuleSuggestion{Module: module, Reason: reason})
	}

	if name := firstExistingFile(dir, openapiSpecs); name != "" {
		add("contract-openapi", name+" found at the repository root")
	}
	if len(globMatches(dir, ".github/workflows/*.y*ml")) > 0 {
		add("ci-pipeline", ".github/workflows/ contains GitHub Actions workflows")
	}

	pkg, ok := loadPackageJSONFile(dir, &StackDetection{}, "package.json")
	playwright := firstExistingFile(dir, playwrightConfigs) != "" || (ok && pkg.has("@playwright/test"))
	if playwright {
		add("ux-wcag", "Playwright suite detected")
		if preset == "web-e2e" {
			add("site-crawl", "Playwright suite detected")
		}
	}
	for _, runner := range mutationRunners {
		if ok && pkg.has(runner) {
			add("mutation", "package.json: "+runner)
			break
		}
	}
	return out
}
