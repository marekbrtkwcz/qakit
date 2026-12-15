package adapter

import (
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/assets"
)

func TestAvailableAndResolve(t *testing.T) {
	avail := Available()
	want := "agy,aider,claude,cline,codex,copilot,cursor,gemini,opencode,vibe,windsurf,zed"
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

	// agy & codex: AGENTS.md (unmanaged) + .agents/skills/
	for _, name := range []string{"agy", "codex"} {
		files, err := registry[name].Render(bundle)
		if err != nil {
			t.Fatalf("%s Render: %v", name, err)
		}
		m := planIndex(t, files)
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
	gemMap := planIndex(t, gemFiles)
	if f, ok := gemMap["GEMINI.md"]; !ok || f.Managed || string(f.Content) != "@./AGENTS.md\n" {
		t.Errorf("gemini: unexpected GEMINI.md: %+v", f)
	}

	// claude: AGENTS.md + CLAUDE.md + .claude/skills/ + .claude/agents/
	claudeFiles, err := registry["claude"].Render(bundle)
	if err != nil {
		t.Fatalf("claude Render: %v", err)
	}
	claudeMap := planIndex(t, claudeFiles)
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
	copilotMap := planIndex(t, copilotFiles)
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
	vibeMap := planIndex(t, vibeFiles)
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
	cursorMap := planIndex(t, cursorFiles)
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
	ocMap := planIndex(t, ocFiles)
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

// TestAGENTSmdFirstAdapters covers the clients that read AGENTS.md natively. They
// deliberately ship no client-specific file, so the rules never live in two
// places: Zed picks the first match of a fixed filename list, Windsurf loads a
// root AGENTS.md as always-on context, and Cline merges .clinerules/ plus
// AGENTS.md. Aider has no AGENTS.md support, so it gets the conventions pointer
// and a read list instead.
func TestAGENTSmdFirstAdapters(t *testing.T) {
	bundle := assets.CoreBundle{
		Preset:   "ai-overlay",
		AgentsMD: []byte("# Project Overlay\n"),
		Skills: []assets.Skill{
			{Name: "qa-quality-gates", RawContent: []byte("---\nname: qa-quality-gates\n---\n# Gates\n")},
		},
		Agents: []assets.Agent{
			{
				Name:        "qa-planner",
				Description: "Plan QA flows",
				Body:        "# Planner Role",
				RawContent:  []byte("---\nname: qa-planner\n---\n# Planner Role\n"),
			},
		},
	}

	// Zed also supports skills, so the pipeline roles stay invocable.
	zedFiles, err := registry["zed"].Render(bundle)
	if err != nil {
		t.Fatalf("zed Render: %v", err)
	}
	zedMap := planIndex(t, zedFiles)
	if f, ok := zedMap["AGENTS.md"]; !ok || f.Managed {
		t.Errorf("zed: expected unmanaged AGENTS.md, got %+v", f)
	}
	if f, ok := zedMap[".agents/skills/qa-quality-gates/SKILL.md"]; !ok || !f.Managed {
		t.Errorf("zed: expected the managed shared skill, got %+v", f)
	}
	if f, ok := zedMap[".agents/skills/qa-planner/SKILL.md"]; !ok || !f.Managed || !strings.Contains(string(f.Content), "user-invocable: true") {
		t.Errorf("zed: expected qa-planner as an invocable skill, got %+v", f)
	}
	for _, shadow := range []string{".rules", ".cursorrules", ".windsurfrules", ".clinerules"} {
		if _, ok := zedMap[shadow]; ok {
			t.Errorf("zed: %s would shadow AGENTS.md in Zed's first-match order", shadow)
		}
	}

	for _, name := range []string{"windsurf", "cline"} {
		files, rerr := registry[name].Render(bundle)
		if rerr != nil {
			t.Fatalf("%s Render: %v", name, rerr)
		}
		byPath := planIndex(t, files)
		if f, ok := byPath["AGENTS.md"]; !ok || f.Managed {
			t.Errorf("%s: expected unmanaged AGENTS.md, got %+v", name, f)
		}
		if f, ok := byPath[".agents/skills/qa-quality-gates/SKILL.md"]; !ok || !f.Managed {
			t.Errorf("%s: expected the managed shared skill, got %+v", name, f)
		}
		for _, clientOnly := range []string{".windsurfrules", ".clinerules/qakit.md", ".clinerules"} {
			if _, ok := byPath[clientOnly]; ok {
				t.Errorf("%s: %s duplicates AGENTS.md in the client's rule budget", name, clientOnly)
			}
		}
	}

	aiderFiles, err := registry["aider"].Render(bundle)
	if err != nil {
		t.Fatalf("aider Render: %v", err)
	}
	aiderMap := planIndex(t, aiderFiles)
	if f, ok := aiderMap["AGENTS.md"]; !ok || f.Managed {
		t.Errorf("aider: expected unmanaged AGENTS.md, got %+v", f)
	}
	conv, ok := aiderMap["CONVENTIONS.md"]
	if !ok || conv.Managed {
		t.Fatalf("aider: expected unmanaged CONVENTIONS.md, got %+v", conv)
	}
	if !strings.Contains(string(conv.Content), "AGENTS.md") {
		t.Errorf("aider: CONVENTIONS.md must point at AGENTS.md:\n%s", conv.Content)
	}
	conf, ok := aiderMap[".aider.conf.yml"]
	if !ok || conf.Managed {
		t.Fatalf("aider: expected unmanaged .aider.conf.yml, got %+v", conf)
	}
	confText := string(conf.Content)
	if !strings.Contains(confText, "read:") ||
		!strings.Contains(confText, "- AGENTS.md") ||
		!strings.Contains(confText, "- CONVENTIONS.md") {
		t.Errorf("aider: .aider.conf.yml must read both files:\n%s", confText)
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

	// agy/codex/gemini: roles must be delivered as invocable skills.
	for _, name := range []string{"agy", "codex", "gemini"} {
		files, err := registry[name].Render(bundle)
		if err != nil {
			t.Fatalf("%s Render: %v", name, err)
		}
		m := planIndex(t, files)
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
	vibeMap := planIndex(t, vibeFiles)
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
	copilotMap := planIndex(t, copilotFiles)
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
	cursorMap := planIndex(t, cursorFiles)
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
	ocMap := planIndex(t, ocFiles)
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

func TestRenderSkillReferencesAcrossAdapters(t *testing.T) {
	bundle := assets.CoreBundle{
		Preset:   "web-e2e",
		AgentsMD: []byte("# Agents\n"),
		Skills: []assets.Skill{
			{
				Name:        "qa-web-e2e",
				Description: "Playwright E2E skill",
				RawContent:  []byte("---\nname: qa-web-e2e\n---\n# Body\n"),
				References: []assets.SkillReference{
					{Name: "mixed-ui.md", Content: []byte("# Mixed UI reference\n")},
				},
			},
		},
	}

	adapters, err := Resolve([]string{"agy", "claude", "opencode", "cursor"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	seen := make(map[string]PlannedFile)
	for _, a := range adapters {
		files, err := a.Render(bundle)
		if err != nil {
			t.Fatalf("%s Render: %v", a.Name(), err)
		}
		for _, f := range files {
			seen[f.Path] = f
		}
	}
	for _, want := range []string{
		".agents/skills/qa-web-e2e/SKILL.md",
		".agents/skills/qa-web-e2e/references/mixed-ui.md",
		".claude/skills/qa-web-e2e/SKILL.md",
		".claude/skills/qa-web-e2e/references/mixed-ui.md",
		".opencode/skills/qa-web-e2e/SKILL.md",
		".opencode/skills/qa-web-e2e/references/mixed-ui.md",
	} {
		f, ok := seen[want]
		if !ok || !f.Managed {
			t.Errorf("missing managed skill/reference file %q", want)
		}
	}
}

// planIndex maps rendered files by path and fails on a duplicate path, which
// would mean one adapter plans the same file twice.
func planIndex(t *testing.T, files []PlannedFile) map[string]PlannedFile {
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
