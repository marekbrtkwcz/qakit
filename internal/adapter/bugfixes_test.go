package adapter

import (
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/assets"
)

func TestAdaptersFailClosedOnUnmappedToolsAndQuoteRoleDescriptions(t *testing.T) {
	bundle := assets.CoreBundle{
		Agents: []assets.Agent{
			{
				Name:        "restricted-role",
				Description: "Strict role: do not edit files",
				Tools:       []string{"WebFetch"},
				Body:        "Role body.",
			},
			{
				Name:            "combo-role",
				Description:     "Combined allow/deny",
				Tools:           []string{"Read", "Edit"},
				DisallowedTools: []string{"Edit"},
				Body:            "Combo body.",
			},
		},
	}

	copilotFiles, err := copilotAdapter{}.Render(bundle)
	if err != nil {
		t.Fatalf("copilot Render: %v", err)
	}
	for _, f := range copilotFiles {
		text := string(f.Content)
		if strings.HasSuffix(f.Path, "restricted-role.agent.md") && !strings.Contains(text, "tools: []\n") {
			t.Fatalf("expected fail-closed 'tools: []' in copilot agent, got:\n%s", text)
		}
		if strings.HasSuffix(f.Path, "combo-role.agent.md") && (!strings.Contains(text, `tools: ["read"]`) || strings.Contains(text, `"edit"`)) {
			t.Fatalf("expected disallowedTools filtered from tools in copilot agent, got:\n%s", text)
		}
	}

	vibeFiles, err := vibeAdapter{}.Render(bundle)
	if err != nil {
		t.Fatalf("vibe Render: %v", err)
	}
	for _, f := range vibeFiles {
		if strings.HasSuffix(f.Path, "restricted-role.toml") && !strings.Contains(string(f.Content), "enabled_tools = []\n") {
			t.Fatalf("expected fail-closed 'enabled_tools = []' in vibe agent, got:\n%s", string(f.Content))
		}
	}

	cursorFiles, err := cursorAdapter{}.Render(bundle)
	if err != nil {
		t.Fatalf("cursor Render: %v", err)
	}
	for _, f := range cursorFiles {
		text := string(f.Content)
		if (strings.HasSuffix(f.Path, "restricted-role.md") || strings.HasSuffix(f.Path, "combo-role.md")) && !strings.Contains(text, "readonly: true\n") {
			t.Fatalf("expected 'readonly: true' in cursor agent %s, got:\n%s", f.Path, text)
		}
	}

	ocFiles, err := opencodeAdapter{}.Render(bundle)
	if err != nil {
		t.Fatalf("opencode Render: %v", err)
	}
	for _, f := range ocFiles {
		text := string(f.Content)
		if strings.HasSuffix(f.Path, "restricted-role.md") {
			if !strings.Contains(text, "\"*\": deny\n") || strings.Contains(text, ": allow") {
				t.Fatalf("expected fail-closed '\"*\": deny' without allow entries in opencode agent, got:\n%s", text)
			}
		}
		if strings.HasSuffix(f.Path, "combo-role.md") {
			if !strings.Contains(text, "\"*\": deny\n") || !strings.Contains(text, "  read: allow\n") || strings.Contains(text, "edit: allow") {
				t.Fatalf("expected disallowedTools filtered from allowlist in opencode agent, got:\n%s", text)
			}
		}
	}

	skillText := string(roleSkillContent(bundle.Agents[0]))
	if !strings.Contains(skillText, `description: "Invoke the restricted-role pipeline role. Strict role: do not edit files"`) {
		t.Fatalf("expected YAML-quoted description in roleSkillContent, got:\n%s", skillText)
	}
}
