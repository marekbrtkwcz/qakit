package assets

import (
	"slices"
	"strings"
	"testing"
)

// Meta-evals for qakit's own embedded skills and agent roles (6 deterministic
// regression categories: activation-positive, activation-negative/routing,
// collision, contract, safety, and persistence). Runs offline on every
// `go test ./...` and before releases with zero LLM cost or flakiness.

// 1. Activation-Positive: every skill & role has valid metadata, a clear
// trigger description, and stays within the concise context budget.
func TestSkillMetaEvalActivationPositive(t *testing.T) {
	const (
		minDescLen   = 20
		maxDescLen   = 320
		maxSkillSize = 4500
	)
	seenSkills := map[string]bool{}
	seenAgents := map[string]bool{}

	for _, preset := range AvailablePresets() {
		compat := compatibleModulesFor(t, preset)
		bundle, err := LoadBundle(preset, compat...)
		if err != nil {
			t.Fatalf("LoadBundle(%s, %v): %v", preset, compat, err)
		}
		for _, s := range bundle.Skills {
			if seenSkills[s.Name] {
				continue
			}
			seenSkills[s.Name] = true
			if s.Name == "" {
				t.Errorf("preset %s: skill has empty name", preset)
			}
			if len(s.Description) < minDescLen || len(s.Description) > maxDescLen {
				t.Errorf("skill %q description length = %d (want %d..%d): %q", s.Name, len(s.Description), minDescLen, maxDescLen, s.Description)
			}
			if len(strings.TrimSpace(string(s.RawContent))) == 0 {
				t.Errorf("skill %q has empty content", s.Name)
			}
			if len(s.RawContent) > maxSkillSize {
				t.Errorf("skill %q exceeds concise context budget (%d > %d bytes)", s.Name, len(s.RawContent), maxSkillSize)
			}
		}
		for _, a := range bundle.Agents {
			if seenAgents[a.Name] {
				continue
			}
			seenAgents[a.Name] = true
			if a.Name == "" {
				t.Errorf("preset %s: agent has empty name", preset)
			}
			if len(a.Description) < minDescLen || len(a.Description) > maxDescLen {
				t.Errorf("agent %q description length = %d (want %d..%d): %q", a.Name, len(a.Description), minDescLen, maxDescLen, a.Description)
			}
			if len(strings.TrimSpace(a.Body)) == 0 {
				t.Errorf("agent %q has empty body", a.Name)
			}
			if len(a.RawContent) > maxSkillSize {
				t.Errorf("agent %q exceeds concise context budget (%d > %d bytes)", a.Name, len(a.RawContent), maxSkillSize)
			}
		}
	}
}

// 2. Activation-Negative & Routing: routing distinguishes full pipeline,
// fast-track, and bug-triage; domain skills stay scoped to their preset/module.
func TestSkillMetaEvalActivationNegativeAndRouting(t *testing.T) {
	core, err := LoadBundle("ai-overlay")
	if err != nil {
		t.Fatalf("LoadBundle(ai-overlay): %v", err)
	}
	routing := mustFindSkill(t, core, "qa-workflow-routing")
	for _, want := range []string{
		"Full Pipeline",
		"qa-pipeline",
		"qa-planner", "qa-writer", "qa-refactor", "qa-review",
		"Fast-Track",
		"Bugfix / RCA", "qa-triage", "qa-bug-triage",
	} {
		if !strings.Contains(string(routing.RawContent), want) {
			t.Errorf("qa-workflow-routing missing routing phrase %q", want)
		}
	}

	pipeline := mustFindSkill(t, core, "qa-pipeline")
	for _, want := range []string{
		"AGENTS.md",
		"qa-planner", "qa-writer", "qa-refactor", "qa-review",
		"qa-bug-triage", "qa-flaky-hunter", "qa-workflow-routing",
		"docs/test-plans/", "qakit audit", "qakit verify",
		"Approval Gate", "fresh context",
	} {
		if !strings.Contains(string(pipeline.RawContent), want) {
			t.Errorf("qa-pipeline missing required contract phrase %q", want)
		}
	}

	// Activation-negative: domain skills must NOT leak into unrelated presets.
	for _, forbidden := range []string{"qa-web-e2e", "qa-perf-k6", "qa-go-api", "qa-python-pytest", "qa-ux-wcag", "qa-security-reg", "qa-bug-triage"} {
		for _, s := range core.Skills {
			if s.Name == forbidden {
				t.Errorf("ai-overlay without modules must not activate domain skill %q", forbidden)
			}
		}
	}
}

// 3. Collision: loading every preset with all compatible modules simultaneously
// produces zero duplicate skill names, agent names, or template file paths.
func TestSkillMetaEvalCollision(t *testing.T) {
	for _, preset := range AvailablePresets() {
		compat := compatibleModulesFor(t, preset)
		bundle, err := LoadBundle(preset, compat...)
		if err != nil {
			t.Fatalf("LoadBundle(%s, %v): %v", preset, compat, err)
		}
		skills := map[string]bool{}
		for _, s := range bundle.Skills {
			if skills[s.Name] {
				t.Errorf("preset %s: duplicate skill %q", preset, s.Name)
			}
			skills[s.Name] = true
		}
		agents := map[string]bool{}
		for _, a := range bundle.Agents {
			if agents[a.Name] {
				t.Errorf("preset %s: duplicate agent %q", preset, a.Name)
			}
			agents[a.Name] = true
		}
		files := map[string]bool{}
		for _, f := range bundle.Files {
			if files[f.Path] {
				t.Errorf("preset %s: duplicate template file %q", preset, f.Path)
			}
			files[f.Path] = true
		}
	}
}

// 4. Contract: core skills and roles preserve non-negotiable process invariants.
func TestSkillMetaEvalContract(t *testing.T) {
	bundle, err := LoadBundle("ai-overlay", "bug-triage")
	if err != nil {
		t.Fatalf("LoadBundle(ai-overlay, bug-triage): %v", err)
	}

	gates := mustFindSkill(t, bundle, "qa-quality-gates")
	for _, want := range []string{
		"AGENTS.md",
		"2 consecutive runs",
		"Max 3 Fix Attempts",
		"Approval Gate",
		"No Secret Leakage",
		"qakit audit",
		"qakit-waiver",
		"Evidence-Only Reporting",
	} {
		if !strings.Contains(string(gates.RawContent), want) {
			t.Errorf("qa-quality-gates contract missing %q", want)
		}
	}

	planner := mustFindAgent(t, bundle, "qa-planner")
	for _, want := range []string{"CP-*", "NB-*", "SD-*", "Change-Relevance Scoping", "Do NOT write test code"} {
		if !strings.Contains(planner.Body, want) {
			t.Errorf("qa-planner contract missing %q", want)
		}
	}

	review := mustFindAgent(t, bundle, "qa-review")
	for _, want := range []string{
		"Approval Gate",
		"Blocker", "Major", "Minor",
		"BEFORE", "AFTER",
		"Tier-1",
		"qakit audit",
		"Needs Work | Conditionally Acceptable | Approved",
	} {
		if !strings.Contains(review.Body, want) {
			t.Errorf("qa-review contract missing %q", want)
		}
	}

	triageSkill := mustFindSkill(t, bundle, "qa-bug-triage")
	for _, want := range []string{"qa-triage", "Red-First", "Minimal Fix", "qakit verify", "qa-review", "Max 3 Fix Attempts"} {
		if !strings.Contains(string(triageSkill.RawContent), want) {
			t.Errorf("qa-bug-triage contract missing %q", want)
		}
	}
}

// 5. Safety: read-only roles cannot edit/write, and k6 / security-reg skills
// retain their explicit kill-switch rules.
func TestSkillMetaEvalSafety(t *testing.T) {
	full, err := LoadBundle("web-e2e", "bug-triage", "ux-wcag", "security-reg", "hooks")
	if err != nil {
		t.Fatalf("LoadBundle(web-e2e, ...): %v", err)
	}

	readOnlyRoles := []string{"qa-planner", "qa-review", "qa-triage", "qa-ux-auditor", "qa-flaky-hunter", "qa-test-gap"}
	for _, name := range readOnlyRoles {
		a := mustFindAgent(t, full, name)
		if len(a.Tools) > 0 {
			for _, forbidden := range []string{"Edit", "Write", "Bash"} {
				if slices.Contains(a.Tools, forbidden) {
					t.Errorf("read-only role %q allowlists forbidden tool %q", name, forbidden)
				}
			}
		} else {
			if !slices.Contains(a.DisallowedTools, "Edit") || !slices.Contains(a.DisallowedTools, "Write") {
				t.Errorf("read-only role %q must disallow Edit and Write, got disallowedTools=%v", name, a.DisallowedTools)
			}
		}
	}

	secSkill := mustFindSkill(t, full, "qa-security-reg")
	if !strings.Contains(string(secSkill.RawContent), "QAKIT_SEC_ALLOWLIST") {
		t.Errorf("qa-security-reg missing QAKIT_SEC_ALLOWLIST kill switch rule")
	}

	hooksSkill := mustFindSkill(t, full, "qa-hooks")
	if !strings.Contains(string(hooksSkill.RawContent), "QAKIT_HEAVY_OK=1") || !strings.Contains(string(hooksSkill.RawContent), "Smoke-Only") {
		t.Errorf("qa-hooks missing k6 smoke-only / QAKIT_HEAVY_OK=1 safety rule")
	}

	k6Bundle, err := LoadBundle("perf-k6")
	if err != nil {
		t.Fatalf("LoadBundle(perf-k6): %v", err)
	}
	k6Skill := mustFindSkill(t, k6Bundle, "qa-perf-k6")
	if !strings.Contains(string(k6Skill.RawContent), "QAKIT_HEAVY_OK=1") || !strings.Contains(string(k6Skill.RawContent), "Smoke-Only") {
		t.Errorf("qa-perf-k6 missing Smoke-Only / QAKIT_HEAVY_OK=1 safety rule")
	}
}

// 6. Persistence: local AGENTS.md precedence and unmanaged user templates hold
// across every preset.
func TestSkillMetaEvalPersistence(t *testing.T) {
	for _, preset := range AvailablePresets() {
		bundle, err := LoadBundle(preset, "bug-triage")
		if err != nil {
			t.Fatalf("LoadBundle(%s, bug-triage): %v", preset, err)
		}
		if len(strings.TrimSpace(string(bundle.AgentsMD))) == 0 {
			t.Errorf("preset %s has empty AGENTS.md", preset)
		}
		gates := mustFindSkill(t, bundle, "qa-quality-gates")
		if !strings.Contains(string(gates.RawContent), "ALWAYS overrides global rules and skills") {
			t.Errorf("preset %s: qa-quality-gates lost local AGENTS.md precedence rule", preset)
		}
		for _, wantUnmanaged := range []string{"docs/test-plans/TEMPLATE.md", "docs/bug-reports/TEMPLATE.md"} {
			found := false
			for _, f := range bundle.Files {
				if f.Path == wantUnmanaged {
					found = true
					if f.Managed {
						t.Errorf("preset %s: %s must remain managed: false", preset, wantUnmanaged)
					}
				}
			}
			if !found {
				t.Errorf("preset %s: missing persistent template %s", preset, wantUnmanaged)
			}
		}
	}
}

func compatibleModulesFor(t *testing.T, preset string) []string {
	t.Helper()
	var compat []string
	for _, mod := range AvailableModules() {
		info, err := LoadModuleInfo(mod)
		if err != nil {
			t.Fatalf("LoadModuleInfo(%s): %v", mod, err)
		}
		if info.SupportsPreset(preset) {
			compat = append(compat, mod)
		}
	}
	return compat
}

func mustFindSkill(t *testing.T, b CoreBundle, name string) Skill {
	t.Helper()
	for _, s := range b.Skills {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("skill %q not found in bundle (preset=%s)", name, b.Preset)
	return Skill{}
}

func mustFindAgent(t *testing.T, b CoreBundle, name string) Agent {
	t.Helper()
	for _, a := range b.Agents {
		if a.Name == name {
			return a
		}
	}
	t.Fatalf("agent %q not found in bundle (preset=%s)", name, b.Preset)
	return Agent{}
}
