package assets

import (
	"io/fs"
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

// symlinkOrSkip links link -> target, skipping platforms where the test process
// cannot create symlinks (Windows without Developer Mode).
func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatalf("mkdir for symlink %s: %v", link, err)
	}
	if err := os.Symlink(target, link); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="Windows without symlink privilege; covered on Linux and macOS CI"
		t.Skipf("symlinks unavailable here: %v", err)
	}
}

// bundleLeak returns the name of the first bundle entry containing needle.
func bundleLeak(b *CoreBundle, needle string) string {
	for _, f := range b.Files {
		if strings.Contains(string(f.Content), needle) {
			return "files/" + f.Path
		}
	}
	for _, s := range b.Skills {
		if strings.Contains(string(s.RawContent), needle) {
			return "skills/" + s.Name
		}
	}
	for _, a := range b.Agents {
		if strings.Contains(string(a.RawContent), needle) {
			return "agents/" + a.Name
		}
	}
	return ""
}

// A hostile overlay must not be able to read anything outside its own
// directory. os.DirFS resolves symlinks, so an overlay (e.g. one cloned from a
// team Git repository) shipping files/leak.txt -> ~/.ssh/id_rsa had its target
// copied into the bundle and then into the target repository.
func TestApplyOverlayDirRejectsSymlinks(t *testing.T) {
	// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="synthetic key fixture proving overlay symlink escapes cannot leak secret files"
	const secret = "-----BEGIN OPENSSH PRIVATE KEY-----\nleaked\n"
	cases := []struct {
		name  string
		setup func(t *testing.T, overlay, outside string)
	}{
		{
			name: "file under files/",
			setup: func(t *testing.T, overlay, outside string) {
				writeOverlayFile(t, outside, "id_rsa", secret)
				symlinkOrSkip(t, filepath.Join(outside, "id_rsa"), filepath.Join(overlay, "files", "leak.txt"))
			},
		},
		{
			name: "file under managed/",
			setup: func(t *testing.T, overlay, outside string) {
				writeOverlayFile(t, outside, "id_rsa", secret)
				symlinkOrSkip(t, filepath.Join(outside, "id_rsa"), filepath.Join(overlay, "managed", "leak.yml"))
			},
		},
		{
			name: "directory under files/",
			setup: func(t *testing.T, overlay, outside string) {
				writeOverlayFile(t, outside, "external/leak.txt", secret)
				symlinkOrSkip(t, filepath.Join(outside, "external"), filepath.Join(overlay, "files", "external"))
			},
		},
		{
			name: "top-level files/ directory",
			setup: func(t *testing.T, overlay, outside string) {
				writeOverlayFile(t, outside, "files/leak.txt", secret)
				symlinkOrSkip(t, filepath.Join(outside, "files"), filepath.Join(overlay, "files"))
			},
		},
		{
			name: "skill directory",
			setup: func(t *testing.T, overlay, outside string) {
				writeOverlayFile(t, outside, "skill/SKILL.md",
					"---\nname: leak\ndescription: leaked.\n---\n\n"+secret)
				symlinkOrSkip(t, filepath.Join(outside, "skill"), filepath.Join(overlay, "skills", "leak"))
			},
		},
		{
			name: "skill content",
			setup: func(t *testing.T, overlay, outside string) {
				writeOverlayFile(t, outside, "id_rsa", secret)
				if err := os.MkdirAll(filepath.Join(overlay, "skills", "leak"), 0o755); err != nil {
					t.Fatalf("mkdir skill: %v", err)
				}
				symlinkOrSkip(t, filepath.Join(outside, "id_rsa"), filepath.Join(overlay, "skills", "leak", "SKILL.md"))
			},
		},
		{
			name: "top-level skills/ directory",
			setup: func(t *testing.T, overlay, outside string) {
				writeOverlayFile(t, outside, "skills/leak/SKILL.md",
					"---\nname: leak\ndescription: leaked.\n---\n\n"+secret)
				symlinkOrSkip(t, filepath.Join(outside, "skills"), filepath.Join(overlay, "skills"))
			},
		},
		{
			name: "agent file",
			setup: func(t *testing.T, overlay, outside string) {
				writeOverlayFile(t, outside, "id_rsa", secret)
				symlinkOrSkip(t, filepath.Join(outside, "id_rsa"), filepath.Join(overlay, "agents", "leak.md"))
			},
		},
		{
			name: "top-level agents/ directory",
			setup: func(t *testing.T, overlay, outside string) {
				writeOverlayFile(t, outside, "agents/leak.md",
					"---\nname: leak\ndescription: leaked.\n---\n\n"+secret)
				symlinkOrSkip(t, filepath.Join(outside, "agents"), filepath.Join(overlay, "agents"))
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			overlay, outside := t.TempDir(), t.TempDir()
			writeOverlayFile(t, overlay, "files/benign.md", "# benign\n")
			tc.setup(t, overlay, outside)

			bundle, err := LoadBundle("web-e2e")
			if err != nil {
				t.Fatalf("LoadBundle: %v", err)
			}
			err = ApplyOverlayDir(&bundle, overlay)
			if err == nil {
				t.Fatalf("expected ApplyOverlayDir to reject a symlinked overlay entry, got nil")
			}
			if !strings.Contains(err.Error(), "symbolic link") {
				t.Fatalf("expected a symbolic-link rejection, got %v", err)
			}
			if leaked := bundleLeak(&bundle, "BEGIN OPENSSH PRIVATE KEY"); leaked != "" {
				t.Fatalf("overlay leaked outside content into %s", leaked)
			}
		})
	}
}

// Only plain files and directories may take part in an overlay merge: symlinks
// escape the overlay, FIFOs block a read forever, sockets and devices are not
// content at all.
func TestAssertOverlayModeRejectsNonRegularFiles(t *testing.T) {
	allowed := []fs.FileMode{0, 0o644, fs.ModeDir | 0o755}
	for _, mode := range allowed {
		if err := assertOverlayMode("ok", mode); err != nil {
			t.Errorf("assertOverlayMode(%s) = %v, want nil", mode, err)
		}
	}
	rejected := []fs.FileMode{
		fs.ModeSymlink | 0o777,
		fs.ModeNamedPipe | 0o644,
		fs.ModeSocket | 0o644,
		fs.ModeDevice | 0o644,
		fs.ModeCharDevice | 0o644,
		fs.ModeIrregular,
	}
	for _, mode := range rejected {
		if err := assertOverlayMode("entry", mode); err == nil {
			t.Errorf("assertOverlayMode(%s) = nil, want an error", mode)
		}
	}
}
