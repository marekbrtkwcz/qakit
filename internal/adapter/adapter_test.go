package adapter

import (
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/assets"
)

func TestAvailableAndResolve(t *testing.T) {
	avail := Available()
	want := "agy,claude,codex,copilot,cursor,gemini,opencode,vibe"
	if strings.Join(avail, ",") != want {
		t.Fatalf("Available() = %v, want %s", avail, want)
	}

	all, err := Resolve([]string{"all"})
	if err != nil {
		t.Fatalf("Resolve(all): %v", err)
	}
	if len(all) != len(avail) {
		t.Fatalf("expected %d adapters for 'all', got %d", len(avail), len(all))
	}

	dedup, err := Resolve([]string{" Claude ", "agy", "CLAUDE", ""})
	if err != nil {
		t.Fatalf("Resolve(dedup): %v", err)
	}
	if len(dedup) != 2 || dedup[0].Name() != "agy" || dedup[1].Name() != "claude" {
		t.Fatalf("expected sorted deduplicated [agy claude], got %+v", dedup)
	}

	for _, bad := range [][]string{{}, {"", "   "}, {"unknown"}} {
		if _, err := Resolve(bad); err == nil {
			t.Errorf("Resolve(%v) expected error, got nil", bad)
		}
	}
}

func TestAdaptersRenderExpectedLayouts(t *testing.T) {
	bundle := assets.CoreBundle{
		Preset:   "ai-overlay",
		AgentsMD: []byte("# Project Overlay\n"),
		Skills: []assets.Skill{
			{
				Name:        "qa-quality-gates",
				Description: "Deterministic quality gates",
				RawContent:  []byte("---\nname: qa-quality-gates\n---\n# Gates\n"),
			},
		},
		Agents: []assets.Agent{
			{
				Name:        "qa-planner",
				Description: `Plan "high-risk" QA flows`,
				Body:        "# Planner Role",
				RawContent:  []byte("---\nname: qa-planner\n---\n# Planner Role\n"),
			},
		},
	}

	indexByPath := func(t *testing.T, files []PlannedFile) map[string]PlannedFile {
		t.Helper()
		m := make(map[string]PlannedFile, len(files))
		for _, f := range files {
			if _, dup := m[f.Path]; dup {
				t.Fatalf("duplicate rendered path %q", f.Path)
			}
			m[f.Path] = f
		}
		return m
	}

	// agy & codex: AGENTS.md (unmanaged) + .agents/skills/
	for _, name := range []string{"agy", "codex"} {
		files, err := registry[name].Render(bundle)
		if err != nil {
			t.Fatalf("%s Render: %v", name, err)
		}
		m := indexByPath(t, files)
		if f, ok := m["AGENTS.md"]; !ok || f.Managed {
			t.Errorf("%s: expected unmanaged AGENTS.md, got %+v", name, f)
		}
		if f, ok := m[".agents/skills/qa-quality-gates/SKILL.md"]; !ok || !f.Managed {
			t.Errorf("%s: expected managed .agents skill, got %+v", name, f)
		}
	}

	// gemini: AGENTS.md + .agents/skills/ + GEMINI.md pointer
	gemFiles, err := registry["gemini"].Render(bundle)
	if err != nil {
		t.Fatalf("gemini Render: %v", err)
	}
	gemMap := indexByPath(t, gemFiles)
	if f, ok := gemMap["GEMINI.md"]; !ok || f.Managed || string(f.Content) != "@./AGENTS.md\n" {
		t.Errorf("gemini: unexpected GEMINI.md: %+v", f)
	}

	// claude: AGENTS.md + CLAUDE.md + .claude/skills/ + .claude/agents/
	claudeFiles, err := registry["claude"].Render(bundle)
	if err != nil {
		t.Fatalf("claude Render: %v", err)
	}
	claudeMap := indexByPath(t, claudeFiles)
	if f, ok := claudeMap["CLAUDE.md"]; !ok || f.Managed || string(f.Content) != "@AGENTS.md\n" {
		t.Errorf("claude: unexpected CLAUDE.md: %+v", f)
	}
	if _, ok := claudeMap[".claude/skills/qa-quality-gates/SKILL.md"]; !ok {
		t.Errorf("claude: missing .claude/skills/qa-quality-gates/SKILL.md")
	}
	if _, ok := claudeMap[".claude/agents/qa-planner.md"]; !ok {
		t.Errorf("claude: missing .claude/agents/qa-planner.md")
	}

	// copilot: AGENTS.md + .agents/skills/ + .github/copilot-instructions.md + .github/agents/*.agent.md
	copilotFiles, err := registry["copilot"].Render(bundle)
	if err != nil {
		t.Fatalf("copilot Render: %v", err)
	}
	copilotMap := indexByPath(t, copilotFiles)
	if f, ok := copilotMap[".github/copilot-instructions.md"]; !ok || f.Managed || !strings.Contains(string(f.Content), "AGENTS.md") {
		t.Errorf("copilot: unexpected copilot-instructions.md: %+v", f)
	}
	if f, ok := copilotMap[".agents/skills/qa-quality-gates/SKILL.md"]; !ok || !f.Managed {
		t.Errorf("copilot: expected managed .agents skill, got %+v", f)
	}
	if a, ok := copilotMap[".github/agents/qa-planner.agent.md"]; !ok || !a.Managed {
		t.Errorf("copilot: expected managed .github/agents/qa-planner.agent.md, got %+v", a)
	} else {
		agentText := string(a.Content)
		if !strings.Contains(agentText, "name: qa-planner") || !strings.Contains(agentText, "# Planner Role") {
			t.Errorf("copilot: unexpected agent content:\n%s", agentText)
		}
	}

	// vibe: AGENTS.md + .agents/skills/ + .vibe/prompts/*.md + .vibe/agents/*.toml
	vibeFiles, err := registry["vibe"].Render(bundle)
	if err != nil {
		t.Fatalf("vibe Render: %v", err)
	}
	vibeMap := indexByPath(t, vibeFiles)
	if p, ok := vibeMap[".vibe/prompts/qa-planner.md"]; !ok || !p.Managed || string(p.Content) != "# Planner Role\n" {
		t.Errorf("vibe: unexpected prompt file: %+v", p)
	}
	tomlFile, ok := vibeMap[".vibe/agents/qa-planner.toml"]
	if !ok || !tomlFile.Managed {
		t.Fatalf("vibe: missing managed .vibe/agents/qa-planner.toml")
	}
	tomlText := string(tomlFile.Content)
	if !strings.Contains(tomlText, `agent_type = "agent"`) ||
		!strings.Contains(tomlText, `description = "Plan \"high-risk\" QA flows"`) ||
		!strings.Contains(tomlText, `system_prompt_id = "qa-planner"`) {
		t.Errorf("vibe: unexpected TOML content:\n%s", tomlText)
	}

	// cursor: AGENTS.md + .agents/skills/ + .cursor/agents/*.md
	cursorFiles, err := registry["cursor"].Render(bundle)
	if err != nil {
		t.Fatalf("cursor Render: %v", err)
	}
	cursorMap := indexByPath(t, cursorFiles)
	if f, ok := cursorMap["AGENTS.md"]; !ok || f.Managed {
		t.Errorf("cursor: expected unmanaged AGENTS.md, got %+v", f)
	}
	if f, ok := cursorMap[".agents/skills/qa-quality-gates/SKILL.md"]; !ok || !f.Managed {
		t.Errorf("cursor: expected managed .agents skill, got %+v", f)
	}
	if a, ok := cursorMap[".cursor/agents/qa-planner.md"]; !ok || !a.Managed {
		t.Errorf("cursor: expected managed .cursor/agents/qa-planner.md, got %+v", a)
	} else {
		agentText := string(a.Content)
		if !strings.Contains(agentText, "name: qa-planner") ||
			!strings.Contains(agentText, `description: "Plan \"high-risk\" QA flows"`) ||
			!strings.Contains(agentText, "# Planner Role") {
			t.Errorf("cursor: unexpected agent content:\n%s", agentText)
		}
		if strings.Contains(agentText, "readonly:") {
			t.Errorf("cursor: unrestricted agent must not set readonly:\n%s", agentText)
		}
	}

	// opencode: AGENTS.md + .opencode/skills/ + .opencode/agents/*.md
	ocFiles, err := registry["opencode"].Render(bundle)
	if err != nil {
		t.Fatalf("opencode Render: %v", err)
	}
	ocMap := indexByPath(t, ocFiles)
	if f, ok := ocMap["AGENTS.md"]; !ok || f.Managed {
		t.Errorf("opencode: expected unmanaged AGENTS.md, got %+v", f)
	}
	if _, ok := ocMap[".agents/skills/qa-quality-gates/SKILL.md"]; ok {
		t.Errorf("opencode: must not emit .agents/skills/ when using .opencode/skills/")
	}
	if f, ok := ocMap[".opencode/skills/qa-quality-gates/SKILL.md"]; !ok || !f.Managed {
		t.Errorf("opencode: expected managed .opencode skill, got %+v", f)
	}
	if a, ok := ocMap[".opencode/agents/qa-planner.md"]; !ok || !a.Managed {
		t.Errorf("opencode: expected managed .opencode/agents/qa-planner.md, got %+v", a)
	} else {
		agentText := string(a.Content)
		if !strings.Contains(agentText, "name: qa-planner") ||
			!strings.Contains(agentText, `description: "Plan \"high-risk\" QA flows"`) ||
			!strings.Contains(agentText, "mode: subagent") ||
			!strings.Contains(agentText, "# Planner Role") {
			t.Errorf("opencode: unexpected agent content:\n%s", agentText)
		}
		if strings.Contains(agentText, "permission:") {
			t.Errorf("opencode: unrestricted agent must not emit permission:\n%s", agentText)
		}
	}
}

func TestRoleDeliveryAndToolRestrictions(t *testing.T) {
	bundle := assets.CoreBundle{
		Preset:   "ai-overlay",
		AgentsMD: []byte("# Project Overlay\n"),
		Agents: []assets.Agent{
			{
				Name:        "qa-planner",
				Description: "Plan QA flows",
				Body:        "# Planner Role",
				Tools:       []string{"Read", "Grep", "Glob"},
			},
			{
				Name:            "qa-review",
				Description:     "Review QA flows",
				Body:            "# Review Role",
				DisallowedTools: []string{"Edit", "Write"},
			},
		},
	}

	indexByPath := func(t *testing.T, files []PlannedFile) map[string]PlannedFile {
		t.Helper()
		m := make(map[string]PlannedFile, len(files))
		for _, f := range files {
			m[f.Path] = f
		}
		return m
	}

	// agy/codex/gemini: roles must be delivered as invocable skills.
	for _, name := range []string{"agy", "codex", "gemini"} {
		files, err := registry[name].Render(bundle)
		if err != nil {
			t.Fatalf("%s Render: %v", name, err)
		}
		m := indexByPath(t, files)
		f, ok := m[".agents/skills/qa-review/SKILL.md"]
		if !ok || !f.Managed {
			t.Errorf("%s: expected role skill .agents/skills/qa-review/SKILL.md, got %+v", name, f)
			continue
		}
		if !strings.Contains(string(f.Content), "user-invocable: true") || !strings.Contains(string(f.Content), "# Review Role") {
			t.Errorf("%s: role skill must be user-invocable and carry the role body:\n%s", name, f.Content)
		}
	}

	// vibe: tool restrictions translated to enabled_tools/disabled_tools.
	vibeFiles, err := registry["vibe"].Render(bundle)
	if err != nil {
		t.Fatalf("vibe Render: %v", err)
	}
	vibeMap := indexByPath(t, vibeFiles)
	plannerTOML := string(vibeMap[".vibe/agents/qa-planner.toml"].Content)
	// Vibe has a native read-only grep tool: the planner keeps search via
	// "grep"; only Glob falls back to bash and is dropped for read-only roles.
	if !strings.Contains(plannerTOML, `enabled_tools = ["read_file", "grep"]`) {
		t.Errorf("vibe qa-planner.toml: expected read-only enabled_tools translation, got:\n%s", plannerTOML)
	}
	if strings.Contains(plannerTOML, "bash") {
		t.Errorf("vibe qa-planner.toml: read-only role must not receive bash:\n%s", plannerTOML)
	}
	reviewTOML := string(vibeMap[".vibe/agents/qa-review.toml"].Content)
	if !strings.Contains(reviewTOML, `disabled_tools = ["edit", "write_file"]`) {
		t.Errorf("vibe qa-review.toml: expected disabled_tools translation, got:\n%s", reviewTOML)
	}

	// copilot: tools allowlist translated to Copilot aliases.
	copilotFiles, err := registry["copilot"].Render(bundle)
	if err != nil {
		t.Fatalf("copilot Render: %v", err)
	}
	copilotMap := indexByPath(t, copilotFiles)
	plannerMD := string(copilotMap[".github/agents/qa-planner.agent.md"].Content)
	if !strings.Contains(plannerMD, `tools: ["read", "search"]`) {
		t.Errorf("copilot qa-planner.agent.md: expected tools allowlist, got:\n%s", plannerMD)
	}
	reviewMD := string(copilotMap[".github/agents/qa-review.agent.md"].Content)
	if !strings.Contains(reviewMD, `tools: ["read", "search", "execute", "todo"]`) {
		t.Errorf("copilot qa-review.agent.md: expected complement tools allowlist, got:\n%s", reviewMD)
	}
	if strings.Contains(reviewMD, `"edit"`) {
		t.Errorf("copilot qa-review.agent.md: edit must not be allowlisted:\n%s", reviewMD)
	}

	// cursor: read-only roles get readonly: true.
	cursorFiles, err := registry["cursor"].Render(bundle)
	if err != nil {
		t.Fatalf("cursor Render: %v", err)
	}
	cursorMap := indexByPath(t, cursorFiles)
	if got := string(cursorMap[".cursor/agents/qa-planner.md"].Content); !strings.Contains(got, "readonly: true\n") {
		t.Errorf("cursor qa-planner.md: expected readonly: true, got:\n%s", got)
	}
	if got := string(cursorMap[".cursor/agents/qa-review.md"].Content); !strings.Contains(got, "readonly: true\n") {
		t.Errorf("cursor qa-review.md: expected readonly: true, got:\n%s", got)
	}

	// opencode: tools allowlist maps to "*": deny + allow entries; disallowedTools maps to deny entries.
	ocFiles, err := registry["opencode"].Render(bundle)
	if err != nil {
		t.Fatalf("opencode Render: %v", err)
	}
	ocMap := indexByPath(t, ocFiles)
	ocPlanner := string(ocMap[".opencode/agents/qa-planner.md"].Content)
	for _, want := range []string{"mode: subagent\n", "permission:\n", "  \"*\": deny\n", "  read: allow\n", "  grep: allow\n", "  glob: allow\n"} {
		if !strings.Contains(ocPlanner, want) {
			t.Errorf("opencode qa-planner.md: missing %q in:\n%s", want, ocPlanner)
		}
	}
	if strings.Contains(ocPlanner, "edit: allow") || strings.Contains(ocPlanner, "bash: allow") {
		t.Errorf("opencode qa-planner.md: read-only role must not allow edit/bash:\n%s", ocPlanner)
	}
	ocReview := string(ocMap[".opencode/agents/qa-review.md"].Content)
	if !strings.Contains(ocReview, "permission:\n  edit: deny\n") {
		t.Errorf("opencode qa-review.md: expected permission edit: deny, got:\n%s", ocReview)
	}
}

func TestCopilotDisallowedToolsRespectsSpecificTools(t *testing.T) {
	bundle := assets.CoreBundle{
		Preset:   "ai-overlay",
		AgentsMD: []byte("# Project Overlay\n"),
		Agents: []assets.Agent{
			{
				Name:            "no-bash",
				Description:     "No shell execution",
				DisallowedTools: []string{"Bash"},
				Body:            "# No Bash",
			},
		},
	}
	files, err := registry["copilot"].Render(bundle)
	if err != nil {
		t.Fatalf("copilot Render: %v", err)
	}
	var got string
	for _, f := range files {
		if f.Path == ".github/agents/no-bash.agent.md" {
			got = string(f.Content)
		}
	}
	if !strings.Contains(got, `tools: ["read", "search", "edit", "todo"]`) {
		t.Fatalf("expected complement without execute, got:\n%s", got)
	}

	ocFiles, err := registry["opencode"].Render(bundle)
	if err != nil {
		t.Fatalf("opencode Render: %v", err)
	}
	var ocGot string
	for _, f := range ocFiles {
		if f.Path == ".opencode/agents/no-bash.md" {
			ocGot = string(f.Content)
		}
	}
	if !strings.Contains(ocGot, "permission:\n  bash: deny\n") || strings.Contains(ocGot, "edit: deny") {
		t.Fatalf("expected only bash: deny in opencode agent, got:\n%s", ocGot)
	}

	cursorFiles, err := registry["cursor"].Render(bundle)
	if err != nil {
		t.Fatalf("cursor Render: %v", err)
	}
	var cursorGot string
	for _, f := range cursorFiles {
		if f.Path == ".cursor/agents/no-bash.md" {
			cursorGot = string(f.Content)
		}
	}
	if strings.Contains(cursorGot, "readonly: true") {
		t.Fatalf("cursor no-bash agent should remain writable, got:\n%s", cursorGot)
	}
}
