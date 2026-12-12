package overlay

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// sshSigner creates an SSH signing key and returns its private key path and
// the allowed_signers line for it. Skips when ssh-keygen is unavailable.
func sshSigner(t *testing.T, principal string) (keyPath, allowedLine string) {
	t.Helper()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		// qakit-waiver: owner=@marekbrtkwcz expires=2027-12-31 reason="platform capability missing (no ssh-keygen on the runner); behavior covered on Linux and macOS CI"
		t.Skip("ssh-keygen not available")
	}
	keyPath = filepath.Join(t.TempDir(), "id_ed25519")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", principal, "-f", keyPath).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	pub, err := os.ReadFile(keyPath + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	return keyPath, principal + " " + strings.TrimSpace(string(pub))
}

// isolateGitConfig points git at a private global config (no user/system
// config leaks in) holding the given allowed signers, and isolates the cache.
func isolateGitConfig(t *testing.T, allowedLines ...string) {
	t.Helper()
	dir := t.TempDir()
	allowed := filepath.Join(dir, "allowed_signers")
	if err := os.WriteFile(allowed, []byte(strings.Join(allowedLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	global := filepath.Join(dir, "gitconfig")
	cfg := "[gpg \"ssh\"]\n\tallowedSignersFile = " + filepath.ToSlash(allowed) + "\n"
	if err := os.WriteFile(global, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Cleanup(SetCacheBaseForTest(t.TempDir()))
}

// initOverlayRepoSigned creates a one-commit overlay repo, signed with keyPath
// when it is non-empty.
func initOverlayRepoSigned(t *testing.T, keyPath string) (repoDir, repoURL string) {
	t.Helper()
	repoDir = t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=qakit-test", "GIT_AUTHOR_EMAIL=signer@example.com",
			"GIT_COMMITTER_NAME=qakit-test", "GIT_COMMITTER_EMAIL=signer@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main")
	skill := filepath.Join(repoDir, "skills", "team", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skill), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skill, []byte("---\nname: team\ndescription: team rules\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	if keyPath != "" {
		run("-c", "gpg.format=ssh", "-c", "user.signingkey="+keyPath, "commit", "-q", "-S", "-m", "signed overlay")
	} else {
		run("commit", "-q", "-m", "unsigned overlay")
	}
	return repoDir, "file:///" + filepath.ToSlash(repoDir)
}

// targetWithPolicy creates a target repo whose .qakit.json sets the signing policy.
func targetWithPolicy(t *testing.T, requireSigned bool) string {
	t.Helper()
	dir := t.TempDir()
	if err := manifest.Save(dir, manifest.Manifest{
		SchemaVersion:        manifest.SchemaVersion,
		Preset:               "ai-overlay",
		Adapters:             []string{"agy"},
		OverlayRequireSigned: requireSigned,
		Files:                map[string]manifest.FileEntry{},
	}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRequireSignedOverlay(t *testing.T) {
	keyPath, trusted := sshSigner(t, "signer@example.com")
	otherKey, _ := sshSigner(t, "stranger@example.com")
	isolateGitConfig(t, trusted)

	t.Run("trusted signature is accepted", func(t *testing.T) {
		_, url := initOverlayRepoSigned(t, keyPath)
		dir, commit, cleanup, err := ResolveDirPinned(targetWithPolicy(t, true), url, "", false, DefaultGitTimeout, nil)
		if err != nil {
			t.Fatalf("signed overlay rejected: %v", err)
		}
		defer cleanup()
		if commit == "" || dir == "" {
			t.Fatalf("expected a resolved commit and dir, got %q %q", commit, dir)
		}
	})

	t.Run("unsigned commit is refused and not cached", func(t *testing.T) {
		_, url := initOverlayRepoSigned(t, "")
		_, _, _, err := ResolveDirPinned(targetWithPolicy(t, true), url, "", false, DefaultGitTimeout, nil)
		if err == nil || !strings.Contains(err.Error(), "no valid trusted signature") {
			t.Fatalf("expected a signature refusal, got %v", err)
		}
		entries, _ := os.ReadDir(CacheRoot())
		for _, e := range entries {
			if !strings.HasPrefix(e.Name(), ".tmp-") {
				data, _ := os.ReadFile(filepath.Join(CacheRoot(), e.Name(), CacheMarker))
				if strings.Contains(string(data), url) {
					t.Fatalf("refused overlay was published to the cache: %s", e.Name())
				}
			}
		}
	})

	t.Run("untrusted signer is refused", func(t *testing.T) {
		_, url := initOverlayRepoSigned(t, otherKey)
		_, _, _, err := ResolveDirPinned(targetWithPolicy(t, true), url, "", false, DefaultGitTimeout, nil)
		if err == nil || !strings.Contains(err.Error(), "no valid trusted signature") {
			t.Fatalf("expected an untrusted-signer refusal, got %v", err)
		}
	})

	t.Run("cache fetched before the policy is verified on a hit", func(t *testing.T) {
		_, url := initOverlayRepoSigned(t, "")
		_, commit, cleanup, err := ResolveDirPinned(targetWithPolicy(t, false), url, "", false, DefaultGitTimeout, nil)
		if err != nil {
			t.Fatalf("policy off: unsigned overlay should resolve: %v", err)
		}
		cleanup()
		_, _, _, err = ResolveDirPinned(targetWithPolicy(t, true), url, commit, false, DefaultGitTimeout, nil)
		if err == nil || !strings.Contains(err.Error(), "no valid trusted signature") {
			t.Fatalf("cache hit must be verified once the policy is on, got %v", err)
		}
	})
}
