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

	if got := actionFor(t, res.Files, "CLAUDE.md"); got != engine.ActionRemove {
		t.Fatalf("expected CLAUDE.md remove, got %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatalf("expected CLAUDE.md to be deleted")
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
	foreign := []byte("# team-owned CLAUDE.md written before qakit\n")
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), foreign, 0o644); err != nil {
		t.Fatalf("seed CLAUDE.md: %v", err)
	}

	res, err := engine.Init(engine.InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"claude"}})
	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if got := actionFor(t, res.Files, "CLAUDE.md"); got != engine.ActionSkipExists {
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
	if got := actionFor(t, syncRes.Files, "CLAUDE.md"); got != engine.ActionConflictSkip {
		t.Fatalf("expected conflict-skip on sync, got %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md")); string(b) != string(foreign) {
		t.Fatalf("foreign CLAUDE.md was overwritten by sync")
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
