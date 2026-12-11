package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/doctor"
)

// Regression test: a tool that is installed but too old must not render [OK]
// (the badge reflects Satisfied = found AND version ok) and must show an
// upgrade hint instead.
func TestDoctorReportOldToolIsNotOK(t *testing.T) {
	oldNode := doctor.CheckResult{
		Tool:         doctor.ToolSpec{Name: "node", Binary: "node", Category: "runtime", MinVersion: "20.19"},
		Found:        true,
		ResolvedPath: "/usr/local/bin/node",
		Version:      "17.1.0",
		VersionOK:    false,
		InstallHint:  "node found as 17.1.0 but 20.19+ is required; upgrade it",
	}

	var buf bytes.Buffer
	if missing := countMissingRequired([]doctor.CheckResult{oldNode}); missing != 1 {
		t.Fatalf("old node must count as missing required, got %d", missing)
	}
	writeDoctorReport(&buf, []doctor.CheckResult{oldNode}, true)
	out := buf.String()
	if strings.Contains(out, "[OK]") {
		t.Fatalf("old node must not show [OK]:\n%s", out)
	}
	if !strings.Contains(out, "upgrade:") || !strings.Contains(out, "20.19+") {
		t.Fatalf("old node must show an upgrade hint with the required floor:\n%s", out)
	}

	// New enough: [OK] and no upgrade line.
	okNode := oldNode
	okNode.Version = "22.1.0"
	okNode.VersionOK = true
	buf.Reset()
	if missing := countMissingRequired([]doctor.CheckResult{okNode}); missing != 0 {
		t.Fatalf("node 22.1.0 satisfies the 20.19 floor, got missing=%d", missing)
	}
	writeDoctorReport(&buf, []doctor.CheckResult{okNode}, true)
	out = buf.String()
	if !strings.Contains(out, "[OK]") || strings.Contains(out, "upgrade:") {
		t.Fatalf("node 22.1.0 must show [OK] without upgrade hint:\n%s", out)
	}
}

// Regression test: CI must run the security probes with their env variables
// wired (JWT/SSRF/rate-limit were silently skipped before) and must exercise
// the Phase 5 presets (vitest, pact, llm-evals, qa-tooling), including the
// EVAL_LIVE guard and the qa-tooling bin entry point.
func TestCIWorkflowCoversProbesAndPhase5Presets(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci.yml: %v", err)
	}
	ci := string(raw)
	wants := []string{
		// Security probe wiring (point: probes were skipped in CI).
		"QAKIT_SEC_JWT_URL",
		"QAKIT_SEC_SSRF_URL",
		"QAKIT_SEC_SSRF_PARAM",
		"QAKIT_SEC_RATELIMIT_URL",
		"QAKIT_SEC_RATELIMIT_BURST",
		"/api/ssrf",
		"/api/limited",
		// Phase 5 preset steps.
		"Verify vitest",
		"Verify pact",
		"Verify llm-evals",
		"Verify qa-tooling",
		// EVAL_LIVE must fail loudly without a provider, and the live chain must
		// run end to end against a fake OpenAI-compatible endpoint (adapter,
		// thresholds, report) so a broken provider path cannot ship.
		"EVAL_LIVE=1",
		"npm run eval:live",
		"fake-provider.mjs",
		"EVAL_PROVIDER=openai",
		"EVAL_API_BASE_URL",
		"eval-report.json",
		// qa-tooling CLI must ship a runnable compiled bin entry point.
		"dist/bin.js",
		// Kill-switch regression payloads: env assignments before npm must
		// not smuggle a heavy run past the allowlist.
		"K6_VUS=500 npm run smoke",
		"PROFILE=load npm run smoke",
	}
	for _, want := range wants {
		if !strings.Contains(ci, want) {
			t.Errorf("ci.yml is missing %q", want)
		}
	}
}

// Regression test: every embedded preset must go through the same CI contract —
// scaffold it, install its Node dependencies, then run `qakit verify`. A preset
// added without a matrix entry would ship unchecked (that is how vitest, pact,
// llm-evals and qa-tooling escaped CI before).
func TestCIWorkflowPresetMatrixCoversEveryPreset(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci.yml: %v", err)
	}
	job := ciWorkflowJobBlock(t, string(raw), "preset-matrix")

	presets := assets.AvailablePresets()
	if len(presets) == 0 {
		t.Fatal("no embedded presets found")
	}
	for _, preset := range presets {
		if !strings.Contains(job, "- "+preset+"\n") {
			t.Errorf("ci.yml preset-matrix does not cover preset %q", preset)
		}
	}
	for _, want := range []string{
		"qakit init --preset",
		"npm install",
		"verify --dir",
	} {
		if !strings.Contains(job, want) {
			t.Errorf("ci.yml preset-matrix is missing %q", want)
		}
	}
}

// ciWorkflowJobBlock returns the YAML block of a job (its header line included,
// its steps, and nothing after the next job).
func ciWorkflowJobBlock(t *testing.T, ci, job string) string {
	t.Helper()
	lines := strings.Split(ci, "\n")
	start := -1
	for i, line := range lines {
		if line == "  "+job+":" {
			start = i
			break
		}
	}
	if start < 0 {
		t.Fatalf("ci.yml has no job %q", job)
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		line := lines[i]
		if len(line) > 2 && line[0] == ' ' && line[1] == ' ' && line[2] != ' ' && strings.HasSuffix(line, ":") {
			end = i
			break
		}
	}
	for end > start && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return strings.Join(lines[start:end], "\n")
}
