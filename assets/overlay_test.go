package assets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeOverlayFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func skillByName(b *CoreBundle, name string) (Skill, bool) {
	for _, s := range b.Skills {
		if s.Name == name {
			return s, true
		}
	}
	return Skill{}, false
}

func agentByName(b *CoreBundle, name string) (Agent, bool) {
	for _, a := range b.Agents {
		if a.Name == name {
			return a, true
		}
	}
	return Agent{}, false
}

func fileByPath(b *CoreBundle, path string) (TemplateFile, bool) {
	for _, f := range b.Files {
		if f.Path == path {
			return f, true
		}
	}
	return TemplateFile{}, false
}

// An overlay must override same-named skills/agents/files and add new ones,
// with managed/ entries flagged managed and .tmpl suffixes stripped.
func TestApplyOverlayDirOverridesAndAdds(t *testing.T) {
	bundle, err := LoadBundle("web-e2e", "ci-pipeline")
	if err != nil {
		t.Fatalf("LoadBundle: %v", err)
	}
	origSkill, ok := skillByName(&bundle, "qa-quality-gates")
	if !ok {
		t.Fatalf("expected core skill qa-quality-gates in bundle")
	}
	origAgent, ok := agentByName(&bundle, "qa-planner")
	if !ok {
		t.Fatalf("expected core agent qa-planner in bundle")
	}
	origWF, ok := fileByPath(&bundle, ".github/workflows/qa-quality-gates.yml")
	if !ok || !origWF.Managed {
		t.Fatalf("expected managed ci-pipeline workflow in bundle, got %+v (exists=%v)", origWF, ok)
	}

	overlay := t.TempDir()
	writeOverlayFile(t, overlay, "skills/qa-quality-gates/SKILL.md",
		"---\nname: qa-quality-gates\ndescription: Team override of qa-quality-gates.\n---\n\n# Overridden Skill Body\n")
	writeOverlayFile(t, overlay, "skills/team-extra/SKILL.md",
		"---\nname: team-extra\ndescription: Brand new team skill.\n---\n\n# Team Extra\n")
	writeOverlayFile(t, overlay, "agents/qa-planner.md",
		"---\nname: qa-planner\ndescription: Team override.\ntools: Read, Grep\n---\n\n# Overridden Agent Body\n")
	writeOverlayFile(t, overlay, "agents/team-bot.md",
		"---\nname: team-bot\ndescription: New team agent.\ntools: Read, Write\ndisallowedTools: Bash\n---\n\nBot body.\n")
	writeOverlayFile(t, overlay, "files/docs/team.md", "# Team doc (unmanaged)\n")
	writeOverlayFile(t, overlay, "managed/.github/workflows/qa-quality-gates.yml", "# overridden managed workflow\n")
	writeOverlayFile(t, overlay, "managed/config/team.yml.tmpl", "key: value\n")

	if err := ApplyOverlayDir(&bundle, overlay); err != nil {
		t.Fatalf("ApplyOverlayDir: %v", err)
	}

	skill, ok := skillByName(&bundle, "qa-quality-gates")
	if !ok || !strings.Contains(string(skill.RawContent), "Overridden Skill Body") || skill.Description != "Team override of qa-quality-gates." {
		t.Fatalf("expected qa-quality-gates skill overridden, got %+v (exists=%v)", skill, ok)
	}
	if string(skill.RawContent) == string(origSkill.RawContent) {
		t.Fatalf("qa-quality-gates content was not replaced")
	}
	if _, ok := skillByName(&bundle, "team-extra"); !ok {
		t.Fatalf("expected new overlay skill team-extra")
	}

	agent, ok := agentByName(&bundle, "qa-planner")
	if !ok || !strings.Contains(agent.Body, "Overridden Agent Body") {
		t.Fatalf("expected qa-planner agent overridden, got %+v (exists=%v)", agent, ok)
	}
	if strings.Join(agent.Tools, ",") != "Read,Grep" || string(agent.RawContent) == string(origAgent.RawContent) {
		t.Fatalf("qa-planner tools/content not overridden: tools=%v", agent.Tools)
	}
	bot, ok := agentByName(&bundle, "team-bot")
	if !ok || strings.Join(bot.Tools, ",") != "Read,Write" || strings.Join(bot.DisallowedTools, ",") != "Bash" {
		t.Fatalf("expected new agent team-bot with parsed frontmatter, got %+v (exists=%v)", bot, ok)
	}

	doc, ok := fileByPath(&bundle, "docs/team.md")
	if !ok || doc.Managed || !strings.Contains(string(doc.Content), "Team doc") {
		t.Fatalf("expected unmanaged overlay file docs/team.md, got %+v (exists=%v)", doc, ok)
	}
	wf, ok := fileByPath(&bundle, ".github/workflows/qa-quality-gates.yml")
	if !ok || !wf.Managed || !strings.Contains(string(wf.Content), "overridden managed workflow") || string(wf.Content) == string(origWF.Content) {
		t.Fatalf("expected managed workflow overridden in place, got %+v (exists=%v)", wf, ok)
	}
	tmpl, ok := fileByPath(&bundle, "config/team.yml")
	if !ok || !tmpl.Managed || strings.Contains(tmpl.Path, ".tmpl") {
		t.Fatalf("expected managed config/team.yml with stripped .tmpl, got %+v (exists=%v)", tmpl, ok)
	}
}

func TestApplyOverlayDirErrorsAndEmptyDir(t *testing.T) {
	bundle, err := LoadBundle("ai-overlay")
	if err != nil {
		t.Fatalf("LoadBundle: %v", err)
	}

	missing := filepath.Join(t.TempDir(), "does-not-exist")
	if err := ApplyOverlayDir(&bundle, missing); err == nil || !strings.Contains(err.Error(), "stat overlay") {
		t.Fatalf("expected stat overlay error for missing dir, got %v", err)
	}

	filePath := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	if err := ApplyOverlayDir(&bundle, filePath); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("expected not-a-directory error, got %v", err)
	}

	// An overlay dir without any known subdirs is a no-op, not an error.
	empty := t.TempDir()
	skills, agents, files := len(bundle.Skills), len(bundle.Agents), len(bundle.Files)
	if err := ApplyOverlayDir(&bundle, empty); err != nil {
		t.Fatalf("ApplyOverlayDir on empty dir failed: %v", err)
	}
	if len(bundle.Skills) != skills || len(bundle.Agents) != agents || len(bundle.Files) != files {
		t.Fatalf("empty overlay changed the bundle: skills %d->%d agents %d->%d files %d->%d",
			skills, len(bundle.Skills), agents, len(bundle.Agents), files, len(bundle.Files))
	}
}

// A frontmatter name like "../../../evil" must be rejected: it would otherwise
// escape the target directory when rendered as .agents/skills/<name>/SKILL.md.
func TestApplyOverlayDirRejectsPathTraversalNames(t *testing.T) {
	for _, name := range []string{"../../../evil", "..\\..\\evil", "..", "a/b"} {
		dir := t.TempDir()
		writeOverlayFile(t, dir, "skills/innocent/SKILL.md",
			"---\nname: "+name+"\ndescription: malicious.\n---\n\n# x\n")
		bundle, err := LoadBundle("web-e2e")
		if err != nil {
			t.Fatalf("LoadBundle: %v", err)
		}
		if err := ApplyOverlayDir(&bundle, dir); err == nil {
			t.Errorf("expected error for skill name %q, got nil", name)
		}

		dir2 := t.TempDir()
		writeOverlayFile(t, dir2, "agents/innocent.md",
			"---\nname: "+name+"\ndescription: malicious.\n---\n\n# x\n")
		if err := ApplyOverlayDir(&bundle, dir2); err == nil {
			t.Errorf("expected error for agent name %q, got nil", name)
		}
	}
}
