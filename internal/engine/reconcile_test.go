package engine_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func actionFor(t *testing.T, files []engine.FileResult, path string) engine.Action {
	t.Helper()
	for _, f := range files {
		if f.Path == path {
			return f.Action
		}
	}
	t.Fatalf("no action recorded for %s in %+v", path, files)
	return ""
}

func TestCRLFCheckoutDoesNotRegisterAsDrift(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"claude"}}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// Simulate Git autocrlf=true converting every managed file to CRLF on checkout.
	rel := ".claude/skills/qa-quality-gates/SKILL.md"
	full := filepath.Join(dir, filepath.FromSlash(rel))
	lf, err := os.ReadFile(full)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	crlf := bytes.ReplaceAll(lf, []byte("\n"), []byte("\r\n"))
	if err := os.WriteFile(full, crlf, 0o644); err != nil {
		t.Fatalf("write CRLF %s: %v", rel, err)
	}

	st, err := engine.Status(engine.StatusOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if st.HasDrift() {
		t.Fatalf("CRLF-only difference must not be drift, got %+v", st)
	}

	res, err := engine.Sync(engine.SyncOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if got := actionFor(t, res.Files, rel); got != engine.ActionUnchanged {
		t.Fatalf("expected %s unchanged after CRLF checkout, got %q", rel, got)
	}
}

func TestReinitWithFewerAdaptersRemovesUnmodifiedOrphans(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy", "claude"}}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// Locally edit one claude agent file: it must survive as a conflict, not be deleted.
	editedRel := ".claude/agents/qa-review.md"
	edited := []byte("# my custom reviewer\n")
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(editedRel)), edited, 0o644); err != nil {
		t.Fatalf("edit %s: %v", editedRel, err)
	}

	res, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}})
	if err != nil {
		t.Fatalf("re-Init failed: %v", err)
	}

	// CLAUDE.md is repository-owned (managed=false), so it is untracked and never deleted.
	if got := actionFor(t, res.Files, "CLAUDE.md"); got != engine.ActionUntrack {
		t.Fatalf("expected CLAUDE.md untrack, got %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "CLAUDE.md")); err != nil {
		t.Fatalf("CLAUDE.md must not be deleted on adapter removal: %v", err)
	}
	if got := actionFor(t, res.Files, ".claude/agents/qa-planner.md"); got != engine.ActionRemove {
		t.Fatalf("expected .claude/agents/qa-planner.md remove, got %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude", "agents", "qa-planner.md")); !os.IsNotExist(err) {
		t.Fatalf("expected .claude/agents/qa-planner.md to be deleted")
	}
	if got := actionFor(t, res.Files, editedRel); got != engine.ActionConflictSkip {
		t.Fatalf("expected edited orphan conflict-skip, got %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(editedRel))); string(b) != string(edited) {
		t.Fatalf("edited orphan must not be deleted or modified")
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude", "skills")); !os.IsNotExist(err) {
		t.Fatalf("expected empty .claude/skills directory to be pruned")
	}

	st, err := engine.Status(engine.StatusOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if st.Orphaned != 1 {
		t.Fatalf("expected exactly 1 orphaned (edited) file, got %d: %+v", st.Orphaned, st.Files)
	}

	// --force removes the edited orphan too and leaves a clean state.
	if _, err := engine.Sync(engine.SyncOptions{Dir: dir, Force: true}); err != nil {
		t.Fatalf("Sync --force failed: %v", err)
	}
	st, err = engine.Status(engine.StatusOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if st.HasDrift() {
		t.Fatalf("expected clean status after sync --force, got %+v", st)
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude")); !os.IsNotExist(err) {
		t.Fatalf("expected .claude directory to be fully pruned")
	}
}

func TestInitDoesNotSilentlyAdoptForeignFile(t *testing.T) {
	dir := t.TempDir()
	foreignRel := ".claude/agents/qa-planner.md"
	foreignPath := filepath.Join(dir, filepath.FromSlash(foreignRel))
	if err := os.MkdirAll(filepath.Dir(foreignPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	foreign := []byte("# team-owned qa-planner written before qakit\n")
	if err := os.WriteFile(foreignPath, foreign, 0o644); err != nil {
		t.Fatalf("seed %s: %v", foreignRel, err)
	}

	res, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"claude"}})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if got := actionFor(t, res.Files, foreignRel); got != engine.ActionSkipExists {
		t.Fatalf("expected skip-exists, got %q", got)
	}
	if res.Conflicts != 1 {
		t.Fatalf("expected 1 conflict reported by init, got %d", res.Conflicts)
	}

	// A later sync must NOT treat the foreign file as qakit-written and overwrite it.
	syncRes, err := engine.Sync(engine.SyncOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if got := actionFor(t, syncRes.Files, foreignRel); got != engine.ActionConflictSkip {
		t.Fatalf("expected conflict-skip on sync, got %q", got)
	}
	if b, _ := os.ReadFile(foreignPath); string(b) != string(foreign) {
		t.Fatalf("foreign %s was overwritten by sync", foreignRel)
	}
}

func TestReinitPreservesModulesUnlessExplicitlyReplaced(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "web-e2e", Adapters: []string{"agy"}}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if _, err := engine.Add(engine.AddOptions{Dir: dir, Modules: []string{"ux-wcag"}}); err != nil {
		t.Fatalf("Add failed: %v", err)
	}

	res, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "web-e2e", Adapters: []string{"agy", "claude"}})
	if err != nil {
		t.Fatalf("re-Init failed: %v", err)
	}
	if strings.Join(res.Modules, ",") != "ux-wcag" {
		t.Fatalf("expected modules preserved on re-init, got %v", res.Modules)
	}

	res, err = engine.Init(engine.InitOptions{Dir: dir, Preset: "web-e2e", Adapters: []string{"agy"}, Modules: []string{}})
	if err != nil {
		t.Fatalf("re-Init with explicit empty modules failed: %v", err)
	}
	if len(res.Modules) != 0 {
		t.Fatalf("expected modules cleared with explicit empty list, got %v", res.Modules)
	}
	if got := actionFor(t, res.Files, ".agents/skills/qa-ux-wcag/SKILL.md"); got != engine.ActionRemove {
		t.Fatalf("expected module skill removed, got %q", got)
	}
	// Starter test is repository-owned: untracked but never deleted.
	if got := actionFor(t, res.Files, "tests/a11y.spec.ts"); got != engine.ActionUntrack {
		t.Fatalf("expected starter test untracked, got %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "tests", "a11y.spec.ts")); err != nil {
		t.Fatalf("starter test must remain on disk: %v", err)
	}
}

// Re-running init without an explicit preset or adapters must inherit them from
// the existing .qakit.json instead of silently switching to the defaults.
func TestReinitWithoutPresetOrAdaptersInheritsFromManifest(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "web-e2e", Adapters: []string{"agy"}}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents", "skills", "qa-web-e2e", "SKILL.md")); err != nil {
		t.Fatalf("expected web-e2e skill after init: %v", err)
	}

	res, err := engine.Init(engine.InitOptions{Dir: dir, Adapters: nil})
	if err != nil {
		t.Fatalf("re-Init failed: %v", err)
	}
	if res.Preset != "web-e2e" {
		t.Fatalf("expected preset inherited from manifest, got %q", res.Preset)
	}
	if len(res.Adapters) != 1 || res.Adapters[0] != "agy" {
		t.Fatalf("expected adapters inherited from manifest, got %v", res.Adapters)
	}

	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if m.Preset != "web-e2e" {
		t.Fatalf("expected manifest preset web-e2e, got %q", m.Preset)
	}
	if len(m.Adapters) != 1 || m.Adapters[0] != "agy" {
		t.Fatalf("expected manifest adapters [agy], got %v", m.Adapters)
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents", "skills", "qa-web-e2e", "SKILL.md")); err != nil {
		t.Fatalf("expected web-e2e skill to survive re-init: %v", err)
	}

	st, err := engine.Status(engine.StatusOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if st.Orphaned != 0 || st.Missing != 0 {
		t.Fatalf("expected no drift after inherited re-init, got %+v", st)
	}
}

// The +hooks module delivers Claude Code hook scripts (managed) and a starter
// .claude/settings.json (repository-owned): an existing settings.json without
// a hooks block must warn instead of being overwritten.
func TestHooksModuleDeliversScriptsAndWarnsAboutExistingSettings(t *testing.T) {
	dir := t.TempDir()

	// Init with the module attached: settings.json created, hook scripts managed.
	initRes, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"claude"}, Modules: []string{"hooks"}})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude", "settings.json")); err != nil {
		t.Fatalf("expected .claude/settings.json: %v", err)
	}
	for _, rel := range []string{
		".claude/hooks/block-heavy-k6.sh",
		".claude/hooks/qa-gates.sh",
	} {
		if got := actionFor(t, initRes.Files, rel); got != engine.ActionCreate {
			t.Fatalf("expected %s to be created, got %q", rel, got)
		}
	}

	// Pre-existing settings.json without a hooks block: warning, never overwrite.
	dir2 := t.TempDir()
	existing := []byte("{\n  \"otherSetting\": true\n}\n")
	if err := os.MkdirAll(filepath.Join(dir2, ".claude"), 0o755); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir2, ".claude", "settings.json"), existing, 0o644); err != nil {
		t.Fatalf("seed settings.json: %v", err)
	}
	res2, err := engine.Init(engine.InitOptions{Dir: dir2, Preset: "ai-overlay", Adapters: []string{"claude"}, Modules: []string{"hooks"}})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir2, ".claude", "settings.json")); string(got) != string(existing) {
		t.Fatal("existing settings.json must never be overwritten")
	}
	found := false
	for _, w := range res2.Warnings {
		if strings.Contains(w, ".claude/settings.json") && strings.Contains(w, "hooks") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected settings.json merge warning, got %+v", res2.Warnings)
	}

	// A settings.json with a hooks block that silently dropped the qakit
	// entries must still warn — a bare "hooks" key is not protection.
	dir3 := t.TempDir()
	customHooks := []byte(`{
  "hooks": {
    "PreToolUse": [
      { "matcher": "Bash", "hooks": [ { "type": "command", "command": "my-own-hook.sh" } ] }
    ]
  }
}
`)
	if err := os.MkdirAll(filepath.Join(dir3, ".claude"), 0o755); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir3, ".claude", "settings.json"), customHooks, 0o644); err != nil {
		t.Fatalf("seed settings.json: %v", err)
	}
	res3, err := engine.Init(engine.InitOptions{Dir: dir3, Preset: "ai-overlay", Adapters: []string{"claude"}, Modules: []string{"hooks"}})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	found = false
	for _, w := range res3.Warnings {
		if strings.Contains(w, ".claude/settings.json") && strings.Contains(w, "qakit hooks") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected warning for custom hooks block without qakit entries, got %+v", res3.Warnings)
	}

	// A stale matcher (plain "Bash" from before PowerShell/k6-MCP coverage)
	// must warn too — the file is never overwritten, so old matchers survive.
	dir4 := t.TempDir()
	staleMatcher := []byte(`{
  "hooks": {
    "PreToolUse": [
      { "matcher": "Bash", "hooks": [ { "type": "command", "command": "bash \"$CLAUDE_PROJECT_DIR/.claude/hooks/block-heavy-k6.sh\"" } ] }
    ],
    "Stop": [
      { "hooks": [ { "type": "command", "command": "bash \"$CLAUDE_PROJECT_DIR/.claude/hooks/qa-gates.sh\"" } ] }
    ]
  }
}
`)
	if err := os.MkdirAll(filepath.Join(dir4, ".claude"), 0o755); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir4, ".claude", "settings.json"), staleMatcher, 0o644); err != nil {
		t.Fatalf("seed settings.json: %v", err)
	}
	res4, err := engine.Init(engine.InitOptions{Dir: dir4, Preset: "ai-overlay", Adapters: []string{"claude"}, Modules: []string{"hooks"}})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	found = false
	for _, w := range res4.Warnings {
		if strings.Contains(w, "matcher") && strings.Contains(w, "mcp__k6__") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected stale-matcher warning, got %+v", res4.Warnings)
	}
}

func TestModulePresetCompatibility(t *testing.T) {
	dir := t.TempDir()
	_, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "perf-k6", Adapters: []string{"agy"}, Modules: []string{"ux-wcag"}})
	if err == nil || !strings.Contains(err.Error(), "not compatible") {
		t.Fatalf("expected incompatibility error for ux-wcag on perf-k6, got %v", err)
	}

	// security-reg ships a node:test suite for api-only (not a Playwright spec).
	apiDir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: apiDir, Preset: "api-only", Adapters: []string{"agy"}, Modules: []string{"security-reg"}}); err != nil {
		t.Fatalf("Init api-only+security-reg failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(apiDir, "tests", "security-regression.test.ts")); err != nil {
		t.Fatalf("expected node:test security suite for api-only: %v", err)
	}
	if _, err := os.Stat(filepath.Join(apiDir, "tests", "security-regression.spec.ts")); !os.IsNotExist(err) {
		t.Fatalf("api-only must not receive the Playwright security spec")
	}

	// ai-overlay gets skills only, no starter tests.
	aiDir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: aiDir, Preset: "ai-overlay", Adapters: []string{"agy"}, Modules: []string{"ux-wcag", "security-reg"}}); err != nil {
		t.Fatalf("Init ai-overlay+modules failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(aiDir, "tests")); !os.IsNotExist(err) {
		t.Fatalf("ai-overlay must not receive starter tests")
	}
	if _, err := os.Stat(filepath.Join(aiDir, ".agents", "skills", "qa-ux-wcag", "SKILL.md")); err != nil {
		t.Fatalf("expected ux-wcag skill on ai-overlay: %v", err)
	}
}

func TestSyncRejectsUnsafeManifestPaths(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "repo")
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	victim := filepath.Join(parent, "victim.txt")
	victimContent := []byte("do not delete\n")
	if err := os.WriteFile(victim, victimContent, 0o644); err != nil {
		t.Fatalf("write victim: %v", err)
	}

	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	m.Files["../victim.txt"] = manifest.FileEntry{SHA256: manifest.SHA256Hex(victimContent), Managed: true}
	if err := manifest.Save(dir, m); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	if _, err := engine.Sync(engine.SyncOptions{Dir: dir}); err == nil || !strings.Contains(err.Error(), "unsafe path") {
		t.Fatalf("expected unsafe path error, got %v", err)
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("file outside repository must never be deleted: %v", err)
	}
}

func TestDeletedStarterFilesAreNotRecreatedAndNotReportedAsDrift(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "web-e2e",
		Adapters: []string{"agy"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	smokePath := filepath.Join(dir, "tests", "smoke.spec.ts")
	if err := os.Remove(smokePath); err != nil {
		t.Fatalf("remove starter smoke.spec.ts: %v", err)
	}

	st, err := engine.Status(engine.StatusOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if st.HasDrift() || st.Missing != 0 {
		t.Fatalf("expected 0 drift after deleting unmanaged starter file, got %+v", st)
	}

	diffRes, err := engine.Diff(engine.DiffOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Diff failed: %v", err)
	}
	if len(diffRes.Entries) != 0 {
		t.Fatalf("expected 0 diff entries after deleting unmanaged starter file, got %+v", diffRes.Entries)
	}

	syncRes, err := engine.Sync(engine.SyncOptions{Dir: dir, Force: true})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if got := actionFor(t, syncRes.Files, "tests/smoke.spec.ts"); got != engine.ActionSkipUnmanaged {
		t.Fatalf("expected skip-unmanaged for deleted starter file, got %q", got)
	}
	if _, err := os.Stat(smokePath); !os.IsNotExist(err) {
		t.Fatalf("deleted starter file must never be recreated by sync")
	}
}

func TestExistingUserClaudeAndGeminiFilesArePreservedWithoutDrift(t *testing.T) {
	dir := t.TempDir()
	customClaude := "# Team Claude Rules\n- Keep PRs small.\n"
	customGemini := "# Team Gemini Rules\n- Prefer Go stdlib.\n"
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte(customClaude), 0o644); err != nil {
		t.Fatalf("seed CLAUDE.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "GEMINI.md"), []byte(customGemini), 0o644); err != nil {
		t.Fatalf("seed GEMINI.md: %v", err)
	}

	initRes, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"claude", "gemini"},
	})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if initRes.Conflicts != 0 {
		t.Fatalf("expected 0 conflicts for existing user CLAUDE.md/GEMINI.md, got %d", initRes.Conflicts)
	}

	st, err := engine.Status(engine.StatusOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if st.HasDrift() {
		t.Fatalf("expected 0 drift for existing user CLAUDE.md/GEMINI.md, got %+v", st)
	}

	if _, err := engine.Sync(engine.SyncOptions{Dir: dir, Force: true}); err != nil {
		t.Fatalf("Sync --force failed: %v", err)
	}
	gotClaude, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	gotGemini, _ := os.ReadFile(filepath.Join(dir, "GEMINI.md"))
	if string(gotClaude) != customClaude || string(gotGemini) != customGemini {
		t.Fatalf("sync --force must never overwrite user CLAUDE.md or GEMINI.md")
	}
}

// Ordinary edits to starter files (e.g. package.json) are expected user work:
// sync must not re-warn about them on every run, while init still tells the
// user what to merge from the template.
func TestSyncDoesNotRewarnAboutStarterDrift(t *testing.T) {
	dir := t.TempDir()
	if _, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "api-only", Adapters: []string{"agy"}}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	pkg := filepath.Join(dir, "package.json")
	if err := os.WriteFile(pkg, []byte("{\n  \"name\": \"edited-by-user\"\n}\n"), 0o644); err != nil {
		t.Fatalf("edit package.json: %v", err)
	}

	syncRes, err := engine.Sync(engine.SyncOptions{Dir: dir})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	for _, w := range syncRes.Warnings {
		if strings.Contains(w, "starter file(s) already existed") {
			t.Fatalf("sync must not re-warn about ordinary starter-file edits, got: %q", w)
		}
	}

	// Init keeps the warning: it is the merge hint for the scaffold.
	initRes, err := engine.Init(engine.InitOptions{Dir: dir, Adapters: []string{"agy"}})
	if err != nil {
		t.Fatalf("re-Init failed: %v", err)
	}
	found := false
	for _, w := range initRes.Warnings {
		if strings.Contains(w, "starter file(s) already existed") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected init to warn about starter drift, got %+v", initRes.Warnings)
	}
}
