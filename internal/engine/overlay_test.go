package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestOverlayLocalDirInitStatusSyncAndClear(t *testing.T) {
	overlayDir := t.TempDir()
	teamSkillDir := filepath.Join(overlayDir, "skills", "team-auth")
	if err := os.MkdirAll(teamSkillDir, 0o755); err != nil {
		t.Fatalf("mkdir overlay skill: %v", err)
	}
	skillPath := filepath.Join(teamSkillDir, "SKILL.md")
	v1 := "---\nname: team-auth\ndescription: Team auth standards.\n---\n\n# Team Auth v1\n"
	if err := os.WriteFile(skillPath, []byte(v1), 0o644); err != nil {
		t.Fatalf("write overlay skill: %v", err)
	}

	repoDir := t.TempDir()
	initRes, err := Init(InitOptions{
		Dir:          repoDir,
		Preset:       "ai-overlay",
		Overlay:      overlayDir,
		Adapters:     []string{"agy", "claude"},
		QakitVersion: "0.5.0",
	})
	if err != nil {
		t.Fatalf("Init with overlay failed: %v", err)
	}
	if initRes.Overlay != overlayDir {
		t.Fatalf("InitResult.Overlay = %q, want %q", initRes.Overlay, overlayDir)
	}

	// Both agy (.agents/skills) and claude (.claude/skills) receive the overlay skill.
	for _, rel := range []string{
		".agents/skills/team-auth/SKILL.md",
		".claude/skills/team-auth/SKILL.md",
	} {
		data, err := os.ReadFile(filepath.Join(repoDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("expected overlay file %s: %v", rel, err)
		}
		if !strings.Contains(string(data), "Team Auth v1") {
			t.Fatalf("unexpected content in %s: %s", rel, string(data))
		}
	}

	// Status should be clean right after init.
	st, err := Status(StatusOptions{Dir: repoDir, QakitVersion: "0.5.0"})
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if st.HasDrift() {
		t.Fatalf("expected zero drift after overlay init, got %+v", st)
	}

	// Update skill in overlay -> status reports outdated, sync updates cleanly.
	v2 := "---\nname: team-auth\ndescription: Team auth standards.\n---\n\n# Team Auth v2\n"
	if err := os.WriteFile(skillPath, []byte(v2), 0o644); err != nil {
		t.Fatalf("update overlay skill: %v", err)
	}
	st, err = Status(StatusOptions{Dir: repoDir, QakitVersion: "0.5.0"})
	if err != nil {
		t.Fatalf("Status after overlay update failed: %v", err)
	}
	if st.Outdated != 2 {
		t.Fatalf("expected 2 outdated overlay skill files, got %+v", st)
	}

	syncRes, err := Sync(SyncOptions{Dir: repoDir, QakitVersion: "0.5.0"})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if syncRes.Conflicts != 0 {
		t.Fatalf("expected 0 conflicts on overlay sync, got %+v", syncRes)
	}
	updated, err := os.ReadFile(filepath.Join(repoDir, ".agents", "skills", "team-auth", "SKILL.md"))
	if err != nil || !strings.Contains(string(updated), "Team Auth v2") {
		t.Fatalf("expected synced overlay v2, got %q (err=%v)", string(updated), err)
	}

	// Passing overlay="none" clears it and removes unmodified overlay files.
	if _, err := Init(InitOptions{Dir: repoDir, Overlay: "none", QakitVersion: "0.5.0"}); err != nil {
		t.Fatalf("Init clear overlay failed: %v", err)
	}
	m, err := manifest.Load(repoDir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if m.Overlay != "" {
		t.Fatalf("expected cleared overlay in manifest, got %q", m.Overlay)
	}
	if _, err := os.Stat(filepath.Join(repoDir, ".agents", "skills", "team-auth", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("expected orphaned overlay skill to be removed, stat err=%v", err)
	}
}

func TestReconcilePreservesManifestVerifyConfig(t *testing.T) {
	repoDir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir:          repoDir,
		Preset:       "ai-overlay",
		Adapters:     []string{"agy"},
		QakitVersion: "0.5.0",
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	m, err := manifest.Load(repoDir)
	if err != nil {
		t.Fatalf("Load manifest failed: %v", err)
	}
	m.Verify = &manifest.VerifyConfig{
		Gates: []manifest.VerifyGate{{Name: "vet", Command: []string{"go", "vet", "./..."}}},
	}
	if err := manifest.Save(repoDir, m); err != nil {
		t.Fatalf("Save manifest failed: %v", err)
	}

	if _, err := Sync(SyncOptions{Dir: repoDir, QakitVersion: "0.5.0"}); err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	after, err := manifest.Load(repoDir)
	if err != nil {
		t.Fatalf("Load manifest after sync failed: %v", err)
	}
	if after.Verify == nil || len(after.Verify.Gates) != 1 || after.Verify.Gates[0].Name != "vet" {
		t.Fatalf("expected Sync to preserve verify.gates, got %+v", after.Verify)
	}
}

func TestIsGitOverlaySource(t *testing.T) {
	for _, src := range []string{
		"https://github.com/acme/qa-overlay.git",
		"https://github.com/acme/qa-overlay.git#main",
		"git@github.com:acme/qa-overlay.git",
		"ssh://git@example.com/team/overlay.git",
		"file:///tmp/overlay.git",
		"./local-repo.git",
	} {
		if !isGitOverlaySource(src) {
			t.Errorf("expected %q to be detected as git overlay source", src)
		}
	}
	for _, src := range []string{"./team-overlay", "../shared/qa", `C:\team\overlay`} {
		if isGitOverlaySource(src) {
			t.Errorf("expected %q to be detected as local dir overlay", src)
		}
	}
}
