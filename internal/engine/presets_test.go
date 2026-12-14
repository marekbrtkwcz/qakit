package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func TestPhase5PresetsInitWithModulesAndZeroDrift(t *testing.T) {
	cases := []struct {
		preset      string
		skillPath   string
		starterFile string
		ciMarker    string
	}{
		{
			preset:      "vitest",
			skillPath:   ".agents/skills/qa-vitest/SKILL.md",
			starterFile: "tests/pricing.test.ts",
			ciMarker:    "QA Quality Gates (vitest)",
		},
		{
			preset:      "pact",
			skillPath:   ".agents/skills/qa-pact/SKILL.md",
			starterFile: "tests/consumer/health.pact.test.ts",
			ciMarker:    "QA Quality Gates (pact)",
		},
		{
			preset:      "llm-evals",
			skillPath:   ".agents/skills/qa-llm-evals/SKILL.md",
			starterFile: "datasets/smoke.jsonl",
			ciMarker:    "QA Quality Gates (llm-evals)",
		},
		{
			preset:      "qa-tooling",
			skillPath:   ".agents/skills/qa-qa-tooling/SKILL.md",
			starterFile: "tests/cli.test.ts",
			ciMarker:    "QA Quality Gates (qa-tooling)",
		},
		{
			preset:      "mobile-e2e",
			skillPath:   ".agents/skills/qa-mobile-e2e/SKILL.md",
			starterFile: "flows/smoke.yaml",
			ciMarker:    "QA Quality Gates (mobile-e2e)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.preset, func(t *testing.T) {
			dir := t.TempDir()
			if _, err := engine.Init(engine.InitOptions{
				Dir:          dir,
				Preset:       tc.preset,
				Modules:      []string{"ci-pipeline", "hooks", "git-hooks"},
				Adapters:     []string{"agy", "claude"},
				QakitVersion: "0.6.0",
			}); err != nil {
				t.Fatalf("Init(%s) failed: %v", tc.preset, err)
			}

			for _, rel := range []string{
				tc.skillPath,
				tc.starterFile,
				"biome.json",
				"package.json",
				"tsconfig.json",
				".claude/hooks/qa-gates.sh",
				".githooks/pre-commit",
				".githooks/pre-push",
			} {
				if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
					t.Errorf("preset %s missing expected file %s: %v", tc.preset, rel, err)
				}
			}

			wf, err := os.ReadFile(filepath.Join(dir, ".github", "workflows", "qa-quality-gates.yml"))
			if err != nil {
				t.Fatalf("read workflow: %v", err)
			}
			if !strings.Contains(string(wf), tc.ciMarker) {
				t.Errorf("workflow for %s missing %q", tc.preset, tc.ciMarker)
			}

			st, err := engine.Status(engine.StatusOptions{Dir: dir, QakitVersion: "0.6.0"})
			if err != nil {
				t.Fatalf("Status(%s) failed: %v", tc.preset, err)
			}
			if st.HasDrift() {
				t.Errorf("expected zero drift right after Init(%s), got modified=%d missing=%d outdated=%d orphaned=%d",
					tc.preset, st.Modified, st.Missing, st.Outdated, st.Orphaned)
			}
		})
	}
}
