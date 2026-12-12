package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestInitDomainPresets(t *testing.T) {
	cases := []struct {
		preset        string
		expectedFiles []string
		expectedSkill string
	}{
		{
			preset: "web-e2e",
			expectedFiles: []string{
				"AGENTS.md",
				"package.json",
				"tsconfig.json",
				"playwright.config.ts",
				"src/api/httpClient.ts",
				"src/schemas/health.schema.ts",
				"src/pages/HomePage.ts",
				"tests/smoke.spec.ts",
			},
			expectedSkill: ".agents/skills/qa-web-e2e/SKILL.md",
		},
		{
			preset: "perf-k6",
			expectedFiles: []string{
				"AGENTS.md",
				"package.json",
				"tsconfig.json",
				"k6/profiles.ts",
				"k6/scenarios/checkout.ts",
				"k6/data/users.json",
			},
			expectedSkill: ".agents/skills/qa-perf-k6/SKILL.md",
		},
		{
			preset: "api-only",
			expectedFiles: []string{
				"AGENTS.md",
				"package.json",
				"tsconfig.json",
				"src/api/client.ts",
				"src/schemas/example.schema.ts",
				"tests/health.api.test.ts",
			},
			expectedSkill: ".agents/skills/qa-api-testing/SKILL.md",
		},
	}

	for _, tc := range cases {
		t.Run(tc.preset, func(t *testing.T) {
			dir := t.TempDir()
			res, err := engine.Init(engine.InitOptions{
				Dir:      dir,
				Preset:   tc.preset,
				Adapters: []string{"agy", "claude"},
			})
			if err != nil {
				t.Fatalf("Init(%s) failed: %v", tc.preset, err)
			}
			if res.Preset != tc.preset {
				t.Fatalf("expected preset %q, got %q", tc.preset, res.Preset)
			}

			for _, rel := range append(tc.expectedFiles, tc.expectedSkill) {
				if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
					t.Errorf("expected file %s to exist: %v", rel, err)
				}
			}

			status, err := engine.Status(engine.StatusOptions{Dir: dir})
			if err != nil {
				t.Fatalf("Status(%s) failed: %v", tc.preset, err)
			}
			if status.HasDrift() {
				t.Fatalf("expected zero drift right after Init(%s), got %+v", tc.preset, status)
			}
		})
	}
}

func TestAddModulesDryRunDeduplicationAndSync(t *testing.T) {
	dir := t.TempDir()

	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "web-e2e",
		Adapters: []string{"agy", "claude"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// Dry-run must not write files or update .qakit.json.
	dryRes, err := engine.Add(engine.AddOptions{
		Dir:     dir,
		Modules: []string{"+ux-wcag"},
		DryRun:  true,
	})
	if err != nil {
		t.Fatalf("Add dry-run failed: %v", err)
	}
	if len(dryRes.AddedModules) != 1 || dryRes.AddedModules[0] != "ux-wcag" {
		t.Fatalf("expected added module [ux-wcag], got %v", dryRes.AddedModules)
	}
	if _, err := os.Stat(filepath.Join(dir, "tests", "a11y.spec.ts")); !os.IsNotExist(err) {
		t.Fatalf("expected dry-run not to write tests/a11y.spec.ts")
	}

	// Real add with leading '+' and duplicate name.
	addRes, err := engine.Add(engine.AddOptions{
		Dir:     dir,
		Modules: []string{"ux-wcag", "+ux-wcag", "+security-reg", "ci-pipeline"},
	})
	if err != nil {
		t.Fatalf("Add failed: %v", err)
	}
	wantModules := []string{"ci-pipeline", "security-reg", "ux-wcag"}
	if strings.Join(addRes.Modules, ",") != strings.Join(wantModules, ",") {
		t.Fatalf("expected sorted deduplicated modules %v, got %v", wantModules, addRes.Modules)
	}

	// Verify module skills, heuristic agent role, starter tests, and preset-tailored CI workflow.
	expectedPaths := []string{
		".agents/skills/qa-ux-wcag/SKILL.md",
		".claude/skills/qa-ux-wcag/SKILL.md",
		".claude/agents/qa-ux-auditor.md",
		"tests/a11y.spec.ts",
		".agents/skills/qa-security-reg/SKILL.md",
		"tests/security-regression.spec.ts",
		".github/workflows/qa-quality-gates.yml",
	}
	for _, rel := range expectedPaths {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("expected module file %s to exist: %v", rel, err)
		}
	}

	ciRaw, err := os.ReadFile(filepath.Join(dir, ".github", "workflows", "qa-quality-gates.yml"))
	if err != nil {
		t.Fatalf("read CI workflow: %v", err)
	}
	if !strings.Contains(string(ciRaw), "playwright test --repeat-each=2") {
		t.Fatalf("expected web-e2e tailored CI workflow, got:\n%s", string(ciRaw))
	}

	// Verify .qakit.json persists modules.
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if strings.Join(m.Modules, ",") != strings.Join(wantModules, ",") {
		t.Fatalf("expected manifest modules %v, got %v", wantModules, m.Modules)
	}

	// User edits starter test (unmanaged) — status must stay OK and sync must never overwrite it.
	a11yPath := filepath.Join(dir, "tests", "a11y.spec.ts")
	customTest := "// custom team test\n"
	if err := os.WriteFile(a11yPath, []byte(customTest), 0o644); err != nil {
		t.Fatalf("edit a11y.spec.ts: %v", err)
	}

	st, err := engine.Status(engine.StatusOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Status after add failed: %v", err)
	}
	if st.HasDrift() {
		t.Fatalf("expected zero drift when editing unmanaged starter file, got %+v", st)
	}

	syncRes, err := engine.Sync(engine.SyncOptions{Dir: dir, Force: true})
	if err != nil {
		t.Fatalf("Sync after add failed: %v", err)
	}
	if strings.Join(syncRes.Modules, ",") != strings.Join(wantModules, ",") {
		t.Fatalf("expected sync to preserve modules %v, got %v", wantModules, syncRes.Modules)
	}
	afterSync, err := os.ReadFile(a11yPath)
	if err != nil {
		t.Fatalf("read a11y.spec.ts: %v", err)
	}
	if string(afterSync) != customTest {
		t.Fatalf("expected starter file tests/a11y.spec.ts to remain untouched even with --force")
	}
}

func TestAddUnknownModuleReturnsError(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"agy"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	_, err := engine.Add(engine.AddOptions{
		Dir:     dir,
		Modules: []string{"nonexistent-module"},
	})
	if err == nil {
		t.Fatalf("expected error for unknown module")
	}
	for _, mod := range assets.AvailableModules() {
		if !strings.Contains(err.Error(), mod) {
			t.Errorf("expected error to list available module %q, got: %v", mod, err)
		}
	}
}

func TestAddBugTriageModule(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "go-api",
		Adapters: []string{"agy", "claude"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	res, err := engine.Add(engine.AddOptions{
		Dir:     dir,
		Modules: []string{"bug-triage"},
	})
	if err != nil {
		t.Fatalf("Add bug-triage failed: %v", err)
	}
	if len(res.AddedModules) != 1 || res.AddedModules[0] != "bug-triage" {
		t.Fatalf("expected added module [bug-triage], got %v", res.AddedModules)
	}

	for _, rel := range []string{
		".agents/skills/qa-bug-triage/SKILL.md",
		".agents/skills/qa-triage/SKILL.md",
		".claude/skills/qa-bug-triage/SKILL.md",
		".claude/agents/qa-triage.md",
		"docs/bug-reports/TEMPLATE.md",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("expected %s to be created: %v", rel, err)
		}
	}

	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("Load manifest failed: %v", err)
	}
	entry, ok := m.Files["docs/bug-reports/TEMPLATE.md"]
	if !ok {
		t.Fatalf("expected docs/bug-reports/TEMPLATE.md in manifest")
	}
	if entry.Managed {
		t.Fatalf("expected docs/bug-reports/TEMPLATE.md to be unmanaged (managed: false)")
	}
}
