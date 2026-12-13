package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOverlayInitScaffoldsValidOverlayAppliedByInit(t *testing.T) {
	overlayDir := filepath.Join(t.TempDir(), "team-overlay")

	// Dry-run must not write anything.
	dry, err := OverlayInit(OverlayInitOptions{Dir: overlayDir, DryRun: true})
	if err != nil {
		t.Fatalf("OverlayInit dry-run: %v", err)
	}
	if !dry.DryRun || len(dry.Files) != len(overlaySkeletonFiles) {
		t.Fatalf("unexpected dry-run result: %+v", dry)
	}
	if _, err := os.Stat(overlayDir); !os.IsNotExist(err) {
		t.Fatalf("dry-run should not create %s", overlayDir)
	}

	// Real run creates the skeleton.
	res, err := OverlayInit(OverlayInitOptions{Dir: overlayDir})
	if err != nil {
		t.Fatalf("OverlayInit: %v", err)
	}
	if len(res.Files) != len(overlaySkeletonFiles) {
		t.Fatalf("expected %d files, got %d", len(overlaySkeletonFiles), len(res.Files))
	}

	// The generated overlay must apply cleanly to a consuming repository.
	targetDir := t.TempDir()
	initRes, err := Init(InitOptions{
		Dir:      targetDir,
		Preset:   "ai-overlay",
		Overlay:  overlayDir,
		Adapters: []string{"agy"},
	})
	if err != nil {
		t.Fatalf("Init with generated overlay: %v", err)
	}
	if initRes.Conflicts != 0 {
		t.Fatalf("unexpected conflicts: %d", initRes.Conflicts)
	}
	for _, want := range []string{
		".agents/skills/team-qa-standards/SKILL.md",
		".agents/skills/team-qa-reviewer/SKILL.md",
		"docs/team-qa-checklist.md",
		"docs/team-qa-policy.md",
	} {
		if _, err := os.Stat(filepath.Join(targetDir, filepath.FromSlash(want))); err != nil {
			t.Errorf("expected overlaid file %s to exist: %v", want, err)
		}
	}
}
