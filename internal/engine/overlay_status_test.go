package engine

import (
	"os"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/lockfile"
)

func TestOverlayStatusOfflineAndCheckOutdated(t *testing.T) {
	useTempOverlayCache(t)
	repoDir, repoURL := initGitOverlayRepo(t, map[string]string{
		"skills/team-git/SKILL.md": "---\nname: team-git\ndescription: v1.\n---\n\n# v1\n",
	})

	dir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Overlay:      repoURL,
		Adapters:     []string{"agy"},
		QakitVersion: "0.10.0",
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	lockBefore, err := os.ReadFile(lockfile.Path(dir))
	if err != nil {
		t.Fatalf("read lockfile before: %v", err)
	}

	// 1. Offline status (Check=false) must never consult the approver.
	approverCalled := false
	offline, err := OverlayStatus(OverlayStatusOptions{
		Dir:             dir,
		Check:           false,
		OverlayApprover: func(string) bool { approverCalled = true; return false },
	})
	if err != nil {
		t.Fatalf("offline OverlayStatus failed: %v", err)
	}
	if approverCalled {
		t.Fatalf("offline OverlayStatus must not consult OverlayApprover")
	}
	if !offline.LockfilePresent || !offline.CachePresent || offline.Checked || offline.Outdated || len(offline.PinnedCommit) != 40 {
		t.Fatalf("unexpected offline OverlayStatus: %+v", offline)
	}

	// 2. Check=true when upstream has not moved reports Checked=true, Outdated=false.
	upToDate, err := OverlayStatus(OverlayStatusOptions{
		Dir:   dir,
		Check: true,
	})
	if err != nil {
		t.Fatalf("up-to-date OverlayStatus --check failed: %v", err)
	}
	if !upToDate.Checked || upToDate.Outdated || upToDate.UpstreamCommit != offline.PinnedCommit {
		t.Fatalf("expected up-to-date check, got %+v", upToDate)
	}

	// 3. Advance upstream and verify Check=true reports Outdated=true WITHOUT mutating lockfile.
	newCommit := commitOverlayChange(t, repoDir, "skills/team-git/SKILL.md", "---\nname: team-git\ndescription: v2.\n---\n\n# v2\n")
	outdated, err := OverlayStatus(OverlayStatusOptions{
		Dir:   dir,
		Check: true,
	})
	if err != nil {
		t.Fatalf("outdated OverlayStatus --check failed: %v", err)
	}
	if !outdated.Checked || !outdated.Outdated || outdated.UpstreamCommit != newCommit || outdated.PinnedCommit != offline.PinnedCommit {
		t.Fatalf("expected outdated check (%s -> %s), got %+v", offline.PinnedCommit, newCommit, outdated)
	}

	lockAfter, err := os.ReadFile(lockfile.Path(dir))
	if err != nil {
		t.Fatalf("read lockfile after: %v", err)
	}
	if string(lockAfter) != string(lockBefore) {
		t.Fatalf("OverlayStatus --check must never modify .qakit.overlay.lock")
	}

	// 4. Denied approver aborts Check=true.
	if _, err := OverlayStatus(OverlayStatusOptions{
		Dir:             dir,
		Check:           true,
		OverlayApprover: func(string) bool { return false },
	}); err == nil || !strings.Contains(err.Error(), "not approved") {
		t.Fatalf("expected approval error, got %v", err)
	}
}

func TestOverlayStatusLocalOverlay(t *testing.T) {
	overlayDir := t.TempDir()
	dir := t.TempDir()
	if _, err := Init(InitOptions{
		Dir:          dir,
		Preset:       "ai-overlay",
		Overlay:      overlayDir,
		Adapters:     []string{"agy"},
		QakitVersion: "0.10.0",
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	res, err := OverlayStatus(OverlayStatusOptions{Dir: dir, Check: true})
	if err != nil {
		t.Fatalf("OverlayStatus local failed: %v", err)
	}
	if !res.Local || res.Outdated || res.Checked {
		t.Fatalf("unexpected local OverlayStatus: %+v", res)
	}
}
