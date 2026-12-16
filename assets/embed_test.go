package assets

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAvailablePresetsAndModules(t *testing.T) {
	wantPresets := []string{"ai-overlay", "api-only", "dotnet-playwright", "go-api", "java-junit", "java-playwright", "llm-evals", "mobile-e2e", "pact", "perf-k6", "python-playwright", "python-pytest", "qa-tooling", "vitest", "web-e2e", "web-scraping"}
	presets := AvailablePresets()
	if len(presets) != len(wantPresets) {
		t.Errorf("preset count = %d (%v), want %d (%v)", len(presets), presets, len(wantPresets), wantPresets)
	}
	for _, want := range wantPresets {
		if !containsString(presets, want) {
			t.Errorf("expected preset %q in %v", want, presets)
		}
	}

	wantModules := []string{"bug-bash", "bug-triage", "ci-diagnostics", "ci-pipeline", "contract-openapi", "flaky-quarantine", "git-hooks", "hooks", "mcp-config", "mutation", "network-mocking", "security-reg", "site-crawl", "test-data", "ux-wcag", "visual-regression"}
	modules := AvailableModules()
	if len(modules) != len(wantModules) {
		t.Errorf("module count = %d (%v), want %d (%v)", len(modules), modules, len(wantModules), wantModules)
	}
	for _, want := range wantModules {
		if !containsString(modules, want) {
			t.Errorf("expected module %q in %v", want, modules)
		}
	}
}

func TestNormalizeModuleName(t *testing.T) {
	cases := map[string]string{
		"ux-wcag":      "ux-wcag",
		"+ux-wcag":     "ux-wcag",
		"  +UX-WCAG  ": "ux-wcag",
		"CI-Pipeline":  "ci-pipeline",
		"   ":          "",
	}
	for in, want := range cases {
		if got := NormalizeModuleName(in); got != want {
			t.Errorf("NormalizeModuleName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLoadModuleInfoAndSupportsPreset(t *testing.T) {
	ux, err := LoadModuleInfo("+ux-wcag")
	if err != nil {
		t.Fatalf("LoadModuleInfo(ux-wcag): %v", err)
	}
	if ux.Name != "ux-wcag" || ux.Description == "" {
		t.Fatalf("unexpected ux-wcag info: %+v", ux)
	}
	if !ux.SupportsPreset("web-e2e") || !ux.SupportsPreset("ai-overlay") {
		t.Errorf("expected ux-wcag to support web-e2e and ai-overlay, got presets=%v", ux.Presets)
	}
	if ux.SupportsPreset("perf-k6") || ux.SupportsPreset("api-only") {
		t.Errorf("expected ux-wcag not to support perf-k6 or api-only, got presets=%v", ux.Presets)
	}

	ci, err := LoadModuleInfo("ci-pipeline")
	if err != nil {
		t.Fatalf("LoadModuleInfo(ci-pipeline): %v", err)
	}
	for _, p := range AvailablePresets() {
		if !ci.SupportsPreset(p) {
			t.Errorf("expected ci-pipeline to support %q", p)
		}
	}

	bt, err := LoadModuleInfo("bug-triage")
	if err != nil {
		t.Fatalf("LoadModuleInfo(bug-triage): %v", err)
	}
	if bt.Name != "bug-triage" || bt.Description == "" {
		t.Fatalf("unexpected bug-triage info: %+v", bt)
	}
	for _, p := range AvailablePresets() {
		if !bt.SupportsPreset(p) {
			t.Errorf("expected bug-triage to support %q", p)
		}
	}

	sec, err := LoadModuleInfo("security-reg")
	if err != nil {
		t.Fatalf("LoadModuleInfo(security-reg): %v", err)
	}
	for _, p := range []string{"ai-overlay", "api-only", "go-api", "llm-evals", "python-pytest", "web-e2e"} {
		if !sec.SupportsPreset(p) {
			t.Errorf("expected security-reg to support %q", p)
		}
	}
	for _, p := range []string{"pact", "perf-k6", "qa-tooling", "vitest"} {
		if sec.SupportsPreset(p) {
			t.Errorf("expected security-reg not to support %q", p)
		}
	}

	for _, mod := range AvailableModules() {
		info, err := LoadModuleInfo(mod)
		if err != nil {
			t.Fatalf("LoadModuleInfo(%q): %v", mod, err)
		}
		if info.Description == "" {
			t.Errorf("module %q has empty description", mod)
		}
		for _, p := range AvailablePresets() {
			if info.SupportsPreset(p) {
				if _, err := LoadBundle(p, mod); err != nil {
					t.Errorf("LoadBundle(%q, %q) failed: %v", p, mod, err)
				}
			}
		}
	}

	if _, err := LoadModuleInfo("nonexistent"); err == nil {
		t.Fatalf("expected error for unknown module")
	}
}

func TestLoadBundleCorePresetAndModuleLayers(t *testing.T) {
	// Web E2E + ux-wcag + ci-pipeline should merge core skills/agents, preset files,
	// module extra role (qa-ux-auditor), preset-specific starter test, and managed CI workflow.
	bundle, err := LoadBundle("WEB-E2E", "+ux-wcag", "ci-pipeline", "ux-wcag")
	if err != nil {
		t.Fatalf("LoadBundle failed: %v", err)
	}
	if bundle.Preset != "web-e2e" {
		t.Errorf("expected normalized preset web-e2e, got %q", bundle.Preset)
	}
	if strings.Join(bundle.Modules, ",") != "ci-pipeline,ux-wcag" {
		t.Errorf("expected deduplicated sorted modules [ci-pipeline,ux-wcag], got %v", bundle.Modules)
	}
	if len(bundle.AgentsMD) == 0 {
		t.Errorf("expected non-empty AGENTS.md")
	}

	hasAgent := func(name string) bool {
		for _, a := range bundle.Agents {
			if a.Name == name {
				return true
			}
		}
		return false
	}
	for _, role := range []string{"qa-planner", "qa-writer", "qa-refactor", "qa-review", "qa-ux-auditor"} {
		if !hasAgent(role) {
			t.Errorf("expected agent role %q in bundle", role)
		}
	}
	for _, a := range bundle.Agents {
		meta, _ := parseFrontmatter(string(a.RawContent))
		switch a.Name {
		case "qa-planner":
			if meta["tools"] != "Read, Grep, Glob" {
				t.Errorf("expected qa-planner tools='Read, Grep, Glob', got %q", meta["tools"])
			}
		case "qa-review", "qa-ux-auditor":
			if meta["disallowedTools"] != "Edit, Write" {
				t.Errorf("expected %s disallowedTools='Edit, Write', got %q", a.Name, meta["disallowedTools"])
			}
			if meta["tools"] != "" {
				t.Errorf("expected %s not to restrict tools allowlist, got %q", a.Name, meta["tools"])
			}
		}
	}

	fileByPath := map[string]TemplateFile{}
	for _, f := range bundle.Files {
		fileByPath[f.Path] = f
	}
	if a11y, ok := fileByPath["tests/a11y.spec.ts"]; !ok || a11y.Managed {
		t.Errorf("expected unmanaged tests/a11y.spec.ts, got %+v (exists=%v)", a11y, ok)
	}
	if wf, ok := fileByPath[".github/workflows/qa-quality-gates.yml"]; !ok || !wf.Managed {
		t.Errorf("expected managed .github/workflows/qa-quality-gates.yml, got %+v (exists=%v)", wf, ok)
	}

	// Default preset fallback in ci-pipeline for ai-overlay.
	aiBundle, err := LoadBundle("ai-overlay", "ci-pipeline")
	if err != nil {
		t.Fatalf("LoadBundle(ai-overlay, ci-pipeline): %v", err)
	}
	foundWF := false
	for _, f := range aiBundle.Files {
		if f.Path == ".github/workflows/qa-quality-gates.yml" && f.Managed {
			foundWF = true
		}
	}
	if !foundWF {
		t.Errorf("expected default ci-pipeline workflow for ai-overlay")
	}

	// go-api + security-reg + ci-pipeline should strip .tmpl extensions cleanly.
	goBundle, err := LoadBundle("go-api", "security-reg", "ci-pipeline")
	if err != nil {
		t.Fatalf("LoadBundle(go-api, security-reg, ci-pipeline): %v", err)
	}
	goFiles := map[string]TemplateFile{}
	for _, f := range goBundle.Files {
		goFiles[f.Path] = f
	}
	for _, want := range []string{
		"go.mod",
		"internal/api/handler.go",
		"internal/api/handler_test.go",
		"internal/api/security_regression_test.go",
	} {
		if f, ok := goFiles[want]; !ok || f.Managed {
			t.Errorf("expected unmanaged %s in go-api bundle, got %+v (exists=%v)", want, f, ok)
		}
	}
	if wf, ok := goFiles[".github/workflows/qa-quality-gates.yml"]; !ok || !wf.Managed || !strings.Contains(string(wf.Content), "go test -race -count=2") {
		t.Errorf("expected managed Go CI workflow for go-api, got %+v (exists=%v)", wf, ok)
	}

	// python-pytest + security-reg + ci-pipeline should strip .tmpl and include security starter.
	pyBundle, err := LoadBundle("python-pytest", "security-reg", "ci-pipeline")
	if err != nil {
		t.Fatalf("LoadBundle(python-pytest, security-reg, ci-pipeline): %v", err)
	}
	pyFiles := map[string]TemplateFile{}
	for _, f := range pyBundle.Files {
		pyFiles[f.Path] = f
	}
	for _, want := range []string{
		"pyproject.toml",
		"src/api_client.py",
		"tests/test_health_contract.py",
		"tests/test_security_regression.py",
	} {
		if f, ok := pyFiles[want]; !ok || f.Managed {
			t.Errorf("expected unmanaged %s in python-pytest bundle, got %+v (exists=%v)", want, f, ok)
		}
	}
	if wf, ok := pyFiles[".github/workflows/qa-quality-gates.yml"]; !ok || !wf.Managed || !strings.Contains(string(wf.Content), "pytest -q") {
		t.Errorf("expected managed Python CI workflow for python-pytest, got %+v (exists=%v)", wf, ok)
	}

	// llm-evals + security-reg + ci-pipeline should include unmanaged LLM guardrail starter.
	llmBundle, err := LoadBundle("llm-evals", "security-reg", "ci-pipeline")
	if err != nil {
		t.Fatalf("LoadBundle(llm-evals, security-reg, ci-pipeline): %v", err)
	}
	llmFiles := map[string]TemplateFile{}
	for _, f := range llmBundle.Files {
		llmFiles[f.Path] = f
	}
	if f, ok := llmFiles["tests/security-guardrails.eval.test.ts"]; !ok || f.Managed {
		t.Errorf("expected unmanaged tests/security-guardrails.eval.test.ts in llm-evals bundle, got %+v (exists=%v)", f, ok)
	}
	if wf, ok := llmFiles[".github/workflows/qa-quality-gates.yml"]; !ok || !wf.Managed || !strings.Contains(string(wf.Content), "QAKIT_SEC_LLM_URL") {
		t.Errorf("expected managed llm-evals CI workflow with QAKIT_SEC_LLM_URL, got %+v (exists=%v)", wf, ok)
	}
}

func TestLoadBundleValidationErrors(t *testing.T) {
	if _, err := LoadBundle("unknown-preset"); err == nil {
		t.Errorf("expected error for unknown preset")
	}
	if _, err := LoadBundle("ai-overlay", "unknown-module"); err == nil {
		t.Errorf("expected error for unknown module")
	}
	if _, err := LoadBundle("perf-k6", "ux-wcag"); err == nil {
		t.Errorf("expected compatibility error for perf-k6 + ux-wcag")
	}
}

func TestParseFrontmatter(t *testing.T) {
	raw := "---\r\n# comment\r\nname: \"demo-skill\"\r\ndescription: 'Line with: colon'\r\ninvalid-line-without-colon\r\n---\r\n\r\n# Heading\r\nBody text.\r\n"
	meta, body := parseFrontmatter(raw)
	if meta["name"] != "demo-skill" {
		t.Errorf("expected name=demo-skill, got %q", meta["name"])
	}
	if meta["description"] != "Line with: colon" {
		t.Errorf("expected description preserved, got %q", meta["description"])
	}
	if body != "# Heading\nBody text." {
		t.Errorf("unexpected body: %q", body)
	}

	noFM, body2 := parseFrontmatter("  Plain markdown without frontmatter  ")
	if len(noFM) != 0 || body2 != "Plain markdown without frontmatter" {
		t.Errorf("unexpected result without frontmatter: meta=%v body=%q", noFM, body2)
	}

	unclosed, body3 := parseFrontmatter("---\nname: broken\nno closing fence")
	if len(unclosed) != 0 || !strings.Contains(body3, "name: broken") {
		t.Errorf("unexpected result for unclosed frontmatter: meta=%v body=%q", unclosed, body3)
	}
}

func TestCoreTestPlanTemplateIncludedAcrossPresets(t *testing.T) {
	for _, preset := range []string{"ai-overlay", "web-e2e"} {
		bundle, err := LoadBundle(preset)
		if err != nil {
			t.Fatalf("LoadBundle(%s): %v", preset, err)
		}
		found := false
		for _, f := range bundle.Files {
			if f.Path == "docs/test-plans/TEMPLATE.md" {
				found = true
				if f.Managed {
					t.Errorf("%s: expected docs/test-plans/TEMPLATE.md to be unmanaged (managed: false)", preset)
				}
				if !strings.Contains(string(f.Content), "CP-01") {
					t.Errorf("%s: unexpected TEMPLATE.md content", preset)
				}
			}
		}
		if !found {
			t.Errorf("%s: missing core docs/test-plans/TEMPLATE.md", preset)
		}
	}
}

func TestJSPresetsExposeDepsUpdateScripts(t *testing.T) {
	var checked int
	for _, preset := range AvailablePresets() {
		bundle, err := LoadBundle(preset)
		if err != nil {
			t.Fatalf("LoadBundle(%s): %v", preset, err)
		}
		hasPkg := false
		hasScriptsDir := false
		hasMenuScript := false
		hasCleanScript := false
		hasConfigDir := false
		hasConfigInclude := false
		hasScriptsInclude := false
		for _, f := range bundle.Files {
			if strings.HasPrefix(f.Path, "scripts/") {
				hasScriptsDir = true
			}
			if f.Path == "scripts/menu.ts" {
				hasMenuScript = true
				if f.Managed {
					t.Errorf("%s: expected scripts/menu.ts to be unmanaged (managed: false)", preset)
				}
				if !strings.Contains(string(f.Content), "@clack/prompts") {
					t.Errorf("%s: scripts/menu.ts must use @clack/prompts", preset)
				}
			}
			if f.Path == "scripts/clean.ts" {
				hasCleanScript = true
				if f.Managed {
					t.Errorf("%s: expected scripts/clean.ts to be unmanaged (managed: false)", preset)
				}
			}
			if strings.HasPrefix(f.Path, "config/") {
				hasConfigDir = true
			}
			if f.Path == "tsconfig.json" {
				if strings.Contains(string(f.Content), `"config/**/*.ts"`) {
					hasConfigInclude = true
				}
				if strings.Contains(string(f.Content), `"scripts/**/*.ts"`) {
					hasScriptsInclude = true
				}
			}
			if f.Path != "package.json" {
				continue
			}
			hasPkg = true
			checked++
			var pkg struct {
				Scripts         map[string]string `json:"scripts"`
				Dependencies    map[string]string `json:"dependencies"`
				DevDependencies map[string]string `json:"devDependencies"`
			}
			if err := json.Unmarshal(f.Content, &pkg); err != nil {
				t.Fatalf("%s/package.json invalid JSON: %v", preset, err)
			}
			for _, script := range []string{"deps:check", "deps:update", "deps:update:major"} {
				if !strings.Contains(pkg.Scripts[script], "npm-check-updates") {
					t.Errorf("%s/package.json missing %q script using npm-check-updates (got %q)", preset, script, pkg.Scripts[script])
				}
			}
			if pkg.Scripts["menu"] != "tsx scripts/menu.ts" {
				t.Errorf("%s/package.json menu script = %q, want %q", preset, pkg.Scripts["menu"], "tsx scripts/menu.ts")
			}
			if pkg.Scripts["clean"] != "tsx scripts/clean.ts" {
				t.Errorf("%s/package.json clean script = %q, want %q", preset, pkg.Scripts["clean"], "tsx scripts/clean.ts")
			}
			for _, dep := range []string{"@clack/prompts", "@faker-js/faker", "dotenv", "tsx"} {
				if pkg.Dependencies[dep] == "" && pkg.DevDependencies[dep] == "" {
					t.Errorf("%s/package.json missing dependency %q", preset, dep)
				}
			}
		}
		if hasPkg && !hasScriptsDir {
			t.Errorf("%s: JS/TS preset must include a root scripts/ folder", preset)
		}
		if hasPkg && !hasMenuScript {
			t.Errorf("%s: JS/TS preset must include scripts/menu.ts", preset)
		}
		if hasPkg && !hasCleanScript {
			t.Errorf("%s: JS/TS preset must include scripts/clean.ts", preset)
		}
		if hasPkg && !hasConfigDir {
			t.Errorf("%s: JS/TS preset must include a root config/ folder", preset)
		}
		if hasPkg && !hasConfigInclude {
			t.Errorf("%s: tsconfig.json must include config/**/*.ts", preset)
		}
		if hasPkg && !hasScriptsInclude {
			t.Errorf("%s: tsconfig.json must include scripts/**/*.ts", preset)
		}
	}
	if checked != 9 {
		t.Fatalf("expected 9 JS/TS presets with package.json, got %d", checked)
	}
}

func TestEnvDrivenPresetsShipEnvExample(t *testing.T) {
	for _, preset := range []string{"web-e2e", "api-only", "perf-k6", "llm-evals", "pact", "mobile-e2e"} {
		bundle, err := LoadBundle(preset)
		if err != nil {
			t.Fatalf("LoadBundle(%s): %v", preset, err)
		}
		files := map[string]TemplateFile{}
		for _, f := range bundle.Files {
			files[f.Path] = f
		}
		envEx, ok := files[".env.example"]
		if !ok {
			t.Errorf("%s: missing .env.example", preset)
			continue
		}
		if envEx.Managed {
			t.Errorf("%s: expected .env.example to be unmanaged (managed: false)", preset)
		}
		if len(strings.TrimSpace(string(envEx.Content))) == 0 {
			t.Errorf("%s: .env.example must not be empty", preset)
		}
		gi, ok := files[".gitignore"]
		if !ok || !strings.Contains(string(gi.Content), ".env.*") || !strings.Contains(string(gi.Content), "!.env.example") {
			t.Errorf("%s: .gitignore must ignore .env.* with !.env.example exception", preset)
		}
		cfg, ok := files["config/env.ts"]
		if !ok {
			t.Errorf("%s: missing config/env.ts", preset)
			continue
		}
		if cfg.Managed {
			t.Errorf("%s: expected config/env.ts to be unmanaged (managed: false)", preset)
		}
		src := string(cfg.Content)
		for _, want := range []string{"interface TestConfig", "loadConfig", "getConfig"} {
			if !strings.Contains(src, want) {
				t.Errorf("%s/config/env.ts missing %q", preset, want)
			}
		}
	}
}

func TestHooksModuleIncludesCopilotHooksConfig(t *testing.T) {
	bundle, err := LoadBundle("perf-k6", "hooks")
	if err != nil {
		t.Fatalf("LoadBundle(perf-k6, hooks): %v", err)
	}
	var copilotHooks *TemplateFile
	for i := range bundle.Files {
		if bundle.Files[i].Path == ".github/hooks/qakit.json" {
			copilotHooks = &bundle.Files[i]
			break
		}
	}
	if copilotHooks == nil {
		t.Fatalf("expected managed .github/hooks/qakit.json in hooks module")
	}
	if !copilotHooks.Managed {
		t.Errorf("expected .github/hooks/qakit.json to be managed: true")
	}
	var parsed struct {
		Version int `json:"version"`
		Hooks   struct {
			PreToolUse []struct {
				Type string `json:"type"`
				Bash string `json:"bash"`
			} `json:"preToolUse"`
			SessionEnd []struct {
				Type string `json:"type"`
				Bash string `json:"bash"`
			} `json:"sessionEnd"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(copilotHooks.Content, &parsed); err != nil {
		t.Fatalf("invalid .github/hooks/qakit.json: %v", err)
	}
	if parsed.Version != 1 || len(parsed.Hooks.PreToolUse) != 2 || len(parsed.Hooks.SessionEnd) != 1 {
		t.Fatalf("unexpected .github/hooks/qakit.json structure: %+v", parsed)
	}
	if !strings.Contains(parsed.Hooks.PreToolUse[0].Bash, "block-heavy-k6.sh") {
		t.Errorf("preToolUse[0] must invoke block-heavy-k6.sh, got %q", parsed.Hooks.PreToolUse[0].Bash)
	}
	if !strings.Contains(parsed.Hooks.PreToolUse[1].Bash, "protect-qa-config.sh") {
		t.Errorf("preToolUse[1] must invoke protect-qa-config.sh, got %q", parsed.Hooks.PreToolUse[1].Bash)
	}
	if !strings.Contains(parsed.Hooks.SessionEnd[0].Bash, "qa-gates.sh") {
		t.Errorf("sessionEnd must invoke qa-gates.sh, got %q", parsed.Hooks.SessionEnd[0].Bash)
	}
}

// Every ci-pipeline workflow (one per preset) must run the qakit job: drift
// check plus silent-skip audit, so `qakit audit` is enforced in CI and not only
// in an opt-in local pre-push hook.
func TestCIPipelineWorkflowsRunQakitStatusAndAudit(t *testing.T) {
	for _, preset := range AvailablePresets() {
		t.Run(preset, func(t *testing.T) {
			b, err := LoadBundle(preset, "ci-pipeline")
			if err != nil {
				t.Fatalf("LoadBundle(%s, ci-pipeline): %v", preset, err)
			}
			var wf string
			for _, f := range b.Files {
				if f.Path == ".github/workflows/qa-quality-gates.yml" {
					wf = string(f.Content)
				}
			}
			if wf == "" {
				t.Fatalf("no qa-quality-gates.yml for preset %s", preset)
			}
			for _, want := range []string{
				"\n  qakit:\n",
				`go install "github.com/marekbrtkwcz/qakit/cmd/qakit@${VERSION}"`,
				"run: qakit status --plain",
				"run: qakit audit --plain --sarif qakit-audit.sarif",
				"github/codeql-action/upload-sarif@819595899d1cfe1cc8699600736abce75d59edb3",
				"vars.QAKIT_CODE_SCANNING == 'true'",
				"security-events: write",
			} {
				if !strings.Contains(wf, want) {
					t.Errorf("workflow for %s lacks %q", preset, want)
				}
			}
		})
	}
}

func TestPresetGitignoresCoverArtifactsAndEnv(t *testing.T) {
	common := []string{".env", ".env.*", "!.env.example", ".qakit/", "*.sarif", "junit.xml", ".DS_Store", "Thumbs.db"}
	presetSpecific := map[string][]string{
		"web-e2e": {
			"playwright-report/", "test-results/", "blob-report/",
			"playwright/.cache/", "playwright/.auth/", ".auth/", "*.har",
			"coverage/", "test-results.xml",
		},
		"api-only":      {"coverage/"},
		"llm-evals":     {"coverage/", "eval-report.json", "eval-report.md"},
		"pact":          {"pacts/", "logs/", "coverage/"},
		"mobile-e2e":    {"wdio-report/", "wdio-logs/", "maestro-report/", "screenshots/", "coverage/"},
		"perf-k6":       {"k6-summary.json"},
		"qa-tooling":    {"coverage/"},
		"vitest":        {"coverage/"},
		"web-scraping":  {"output/", "coverage/"},
		"go-api":        {"coverage.out", "coverage.html"},
		"python-pytest": {".pytest_cache/", ".mypy_cache/", ".ruff_cache/", "htmlcov/", "coverage.xml"},
	}

	var checked int
	for _, preset := range AvailablePresets() {
		bundle, err := LoadBundle(preset)
		if err != nil {
			t.Fatalf("LoadBundle(%s): %v", preset, err)
		}
		var raw string
		hasGI := false
		for _, f := range bundle.Files {
			if f.Path == ".gitignore" {
				raw = string(f.Content)
				hasGI = true
				break
			}
		}
		if !hasGI {
			continue
		}
		checked++

		lines := map[string]bool{}
		for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
			lines[strings.TrimSpace(line)] = true
		}

		for _, want := range common {
			if !lines[want] {
				t.Errorf("%s/.gitignore missing common entry %q", preset, want)
			}
		}
		for _, want := range presetSpecific[preset] {
			if !lines[want] {
				t.Errorf("%s/.gitignore missing preset-specific entry %q", preset, want)
			}
		}
	}
	if checked != 11 {
		t.Fatalf("expected 11 presets with .gitignore, got %d", checked)
	}
}
