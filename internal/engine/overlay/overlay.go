package overlay

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/lockfile"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// Approver is consulted before a remote overlay source is fetched. Returning
// false aborts the operation. A nil Approver allows every source (library
// default); the CLI always installs one so a remote overlay recorded in a
// cloned .qakit.json is never fetched without explicit user consent, and the
// MCP server installs one that denies network fetches.
type Approver func(source string) bool

// DefaultGitTimeout bounds a single `git clone` of a remote overlay.
const DefaultGitTimeout = 60 * time.Second

// isGitOverlaySource reports whether source should be fetched via `git clone`.
func isGitOverlaySource(source string) bool {
	s := strings.TrimSpace(source)
	repo, _ := splitOverlayRef(s)
	lower := strings.ToLower(repo)
	return strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "ssh://") ||
		strings.HasPrefix(lower, "file://") ||
		strings.HasPrefix(lower, "git@") ||
		strings.HasSuffix(lower, ".git")
}

// IsRemoteSource reports whether source would be fetched via `git clone`.
// The CLI uses it to decide when an overlay needs explicit user approval.
func IsRemoteSource(source string) bool {
	return isGitOverlaySource(source)
}

// validateOverlayRef rejects repository URLs and refs that could be parsed as
// git options (e.g. `--upload-pack=<cmd>` from a tampered .qakit.json), which
// would otherwise execute arbitrary commands during `git clone`.
func validateOverlayRef(repo, ref string) error {
	if strings.HasPrefix(repo, "-") {
		return fmt.Errorf("refusing unsafe overlay source %q: repository must not start with '-'", repo)
	}
	if ref != "" && strings.HasPrefix(ref, "-") {
		return fmt.Errorf("refusing unsafe overlay ref %q: ref must not start with '-'", ref)
	}
	return nil
}

// splitOverlayRef splits an optional `#branch-or-tag` suffix from a Git overlay URL.
func splitOverlayRef(source string) (repo, ref string) {
	if idx := strings.LastIndex(source, "#"); idx > 0 {
		return source[:idx], strings.TrimSpace(source[idx+1:])
	}
	return source, ""
}

// cacheBase overrides the overlay cache root in tests (empty uses the user
// cache dir).
var cacheBase = ""

// SetCacheBaseForTest overrides the overlay cache root and returns a cleanup
// function that restores the previous value. Test-only hook: it is exported
// because internal/engine integration tests (a different package) must
// isolate the persistent cache too; production code never calls it.
func SetCacheBaseForTest(dir string) func() {
	old := cacheBase
	cacheBase = dir
	return func() { cacheBase = old }
}

// CacheMarker records what a cache dir holds so stale pins for the same
// source can be pruned and the cache stays debuggable.
const CacheMarker = "qakit-overlay-source"

// CacheRoot returns the persistent overlay cache root.
func CacheRoot() string {
	if cacheBase != "" {
		return cacheBase
	}
	b, err := os.UserCacheDir()
	if err != nil {
		b = os.TempDir()
	}
	return filepath.Join(b, "qakit", "overlays")
}

// CacheDir returns the persistent cache directory for one exact
// (source, commit) pair. Keying by commit means `qakit status` and the
// pre-commit hook work offline at the pinned commit, and `qakit overlay update`
// can publish a new commit without destroying the old one mid-flight.
func CacheDir(source, commit string) string {
	sum := sha256.Sum256([]byte(source + "@" + commit))
	return filepath.Join(CacheRoot(), hex.EncodeToString(sum[:])[:16])
}

// writeOverlayCacheMarker records source and commit inside a cache dir.
func writeOverlayCacheMarker(dir, source, commit string) {
	_ = os.WriteFile(filepath.Join(dir, CacheMarker), []byte(source+"\n"+commit+"\n"), 0o644)
}

// requireSignedOverlay reports whether the repository at targetDir opted into
// signed overlay commits. No manifest (first init) means no policy yet.
func requireSignedOverlay(targetDir string) bool {
	if targetDir == "" {
		return false
	}
	m, err := manifest.Load(targetDir)
	return err == nil && m.OverlayRequireSigned
}

// verifyCommitSignature runs `git verify-commit` on commit inside dir. Trust
// comes from the user's git configuration: the GPG keyring, or
// gpg.ssh.allowedSignersFile for SSH signatures.
func verifyCommitSignature(dir, source, commit string, timeout time.Duration) error {
	if !lockfile.ValidCommit(commit) {
		return fmt.Errorf("overlay %q: commit %q is not a valid commit SHA; refusing to verify it", source, commit)
	}
	if timeout <= 0 {
		timeout = DefaultGitTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := gitCmd(ctx, "-C", dir, "verify-commit", commit).CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			detail = err.Error()
		}
		return fmt.Errorf("overlay %q: commit %s has no valid trusted signature (overlayRequireSigned is set in %s): %s; "+
			"sign overlay commits and trust the signer locally (GPG keyring, or gpg.ssh.allowedSignersFile for SSH signatures)",
			source, commit, manifest.FileName, detail)
	}
	return nil
}

func gitCmd(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	return cmd
}

// PruneCache removes cached clones of the same source pinned to other
// commits, keeping only keepCommit.
func PruneCache(source, keepCommit string) {
	base := CacheRoot()
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(base, e.Name())
		raw, err := os.ReadFile(filepath.Join(dir, CacheMarker))
		if err != nil {
			continue
		}
		lines := strings.SplitN(strings.TrimSpace(string(raw)), "\n", 2)
		if len(lines) == 0 || strings.TrimSpace(lines[0]) != source {
			continue
		}
		commit := ""
		if len(lines) > 1 {
			commit = strings.TrimSpace(lines[1])
		}
		if commit == keepCommit {
			continue
		}
		// Best-effort removal: rename aside first so a concurrent reader that
		// already resolved this path does not see it vanish mid-operation,
		// then remove the tombstone.
		tombstone := filepath.Join(base, ".pruned-"+e.Name())
		_ = os.RemoveAll(tombstone)
		if err := os.Rename(dir, tombstone); err == nil {
			_ = os.RemoveAll(tombstone)
		} else {
			_ = os.RemoveAll(dir)
		}
	}
}

// PinnedCommit returns the commit the overlay is pinned to: the
// lockfile wins (its commit is validated by lockfile.Load), the manifest
// field is the fallback for repositories written before the lockfile existed.
// The manifest value is validated too: it must never reach `git fetch` as an
// option (a hand-edited .qakit.json with overlay_commit "--upload-pack=..."
// would otherwise execute a command), so an invalid value yields no pin.
func PinnedCommit(dir string, prev *manifest.Manifest) (string, error) {
	lf, err := lockfile.Load(dir)
	if err != nil {
		// A lockfile that exists but is broken must not be silently skipped:
		// otherwise the pin stops working without a trace and the latest
		// overlay version is used instead. The error tells the user how to
		// repair it, because a broken lockfile would otherwise also block
		// `overlay update` and `init --overlay none`.
		return "", fmt.Errorf("load %s: %w (broken lockfile blocks every overlay operation; remove %s to reset the pin, then re-run 'qakit overlay update')", lockfile.FileName, err, lockfile.FileName)
	}
	if lf.Overlay != nil {
		pinned := strings.ToLower(lf.Commit())
		if pinned != "" && (prev == nil || strings.TrimSpace(prev.Overlay) == "" || strings.TrimSpace(lf.Overlay.Source) == strings.TrimSpace(prev.Overlay)) {
			return pinned, nil
		}
	}
	if prev != nil && lockfile.ValidCommit(strings.TrimSpace(prev.OverlayCommit)) {
		return strings.ToLower(strings.TrimSpace(prev.OverlayCommit)), nil
	}
	return "", nil
}

// WriteLock records the overlay pin in .qakit.overlay.lock, preserving
// resolvedAt when the pin did not move. An empty overlay, a local overlay, or
// an unresolved commit removes the lockfile.
func WriteLock(dir, overlay, commit string) error {
	path := lockfile.Path(dir)
	if overlay == "" || commit == "" || !isGitOverlaySource(overlay) {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", lockfile.FileName, err)
		}
		return nil
	}
	resolvedAt := time.Now().UTC().Format(time.RFC3339)
	if prev, err := lockfile.Load(dir); err == nil && prev.Overlay != nil &&
		prev.Overlay.Source == overlay && prev.Commit() == commit && prev.Overlay.ResolvedAt != "" {
		resolvedAt = prev.Overlay.ResolvedAt
	}
	return lockfile.Save(dir, lockfile.File{
		SchemaVersion: lockfile.SchemaVersion,
		Overlay: &lockfile.Overlay{
			Source:     overlay,
			Commit:     commit,
			ResolvedAt: resolvedAt,
		},
	})
}

// gitHead returns the commit SHA at HEAD of dir, or "" when it cannot be read.
func gitHead(dir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := gitCmd(ctx, "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// ResolveDir resolves a local directory path or a cached Git overlay.
// The caller must invoke cleanup.
func ResolveDir(targetDir, source string) (string, func(), error) {
	dir, _, cleanup, err := ResolveDirPinned(targetDir, source, "", false, DefaultGitTimeout, nil)
	return dir, cleanup, err
}

// ResolveDirWithTimeout resolves a local directory path or a cached Git overlay
// with an explicit git clone timeout.
func ResolveDirWithTimeout(targetDir, source string, timeout time.Duration) (string, func(), error) {
	dir, _, cleanup, err := ResolveDirPinned(targetDir, source, "", false, timeout, nil)
	return dir, cleanup, err
}

// ResolveDirPinned resolves an overlay source and, for Git sources, also
// returns the resolved commit SHA. pinnedCommit is the lockfile/.qakit.json SHA:
// the cache holds clones keyed by (source, commit), so a matching pin is reused
// without any network access (offline hooks, CI) and WITHOUT asking for
// approval — nothing is fetched. A cache miss needs a network fetch, which is
// gated by approver (nil means consent, e.g. MCP tool calls). On a miss the
// pinned SHA is fetched and checked out explicitly: the branch HEAD must never
// silently move the pin. refresh bypasses the cache entirely
// (`qakit overlay update`).
func ResolveDirPinned(targetDir, source, pinnedCommit string, refresh bool, timeout time.Duration, approver Approver) (string, string, func(), error) {
	return ResolveDirPinnedWithPolicy(targetDir, source, pinnedCommit, refresh, false, timeout, approver)
}

// ResolveDirPinnedWithPolicy is ResolveDirPinned with an explicit
// forceRequireSigned flag so initial `qakit init --require-signed-overlay` can
// enforce `git verify-commit` before any .qakit.json exists on disk.
func ResolveDirPinnedWithPolicy(targetDir, source, pinnedCommit string, refresh, forceRequireSigned bool, timeout time.Duration, approver Approver) (string, string, func(), error) {
	noop := func() {}
	source = strings.TrimSpace(source)
	if source == "" {
		return "", "", noop, nil
	}

	if isGitOverlaySource(source) {
		repo, ref := splitOverlayRef(source)
		if err := validateOverlayRef(repo, ref); err != nil {
			return "", "", noop, err
		}
		refIsCommit := ref != "" && lockfile.ValidCommit(ref)
		// When the URL itself pins a 40-char commit SHA (#<sha>), treat it as
		// the target commit so cache lookup and checkout both target that SHA.
		if timeout <= 0 {
			timeout = DefaultGitTimeout
		}
		pinnedCommit = strings.ToLower(strings.TrimSpace(pinnedCommit))
		if refIsCommit {
			ref = strings.ToLower(ref)
		}
		if pinnedCommit == "" && refIsCommit {
			pinnedCommit = ref
		}
		requireSigned := forceRequireSigned || requireSignedOverlay(targetDir)
		if !refresh {
			if pinnedCommit != "" {
				cacheDir := CacheDir(source, pinnedCommit)
				if info, err := os.Stat(cacheDir); err == nil && info.IsDir() {
					if head := gitHead(cacheDir); head == pinnedCommit {
						// The cache may predate the signing policy: verify it
						// too instead of trusting whatever was fetched before.
						if requireSigned {
							if err := verifyCommitSignature(cacheDir, source, head, timeout); err != nil {
								return "", "", noop, err
							}
						}
						return cacheDir, head, noop, nil
					}
				}
			}
		}

		if approver != nil && !approver(source) {
			return "", "", noop, fmt.Errorf("overlay source %q was not approved; refusing to fetch it (cache miss at the pinned commit)", source)
		}

		// Create the staging directory inside CacheRoot so the rename into
		// cacheDir stays on the same filesystem (avoiding EXDEV across /tmp
		// tmpfs and ~/.cache on Linux or separate drives on Windows).
		cacheRoot := CacheRoot()
		tmpParent := ""
		if err := os.MkdirAll(cacheRoot, 0o755); err == nil {
			tmpParent = cacheRoot
		}
		tmpDir, err := os.MkdirTemp(tmpParent, ".tmp-qakit-overlay-*")
		if err != nil {
			return "", "", noop, fmt.Errorf("create temp dir for overlay: %w", err)
		}

		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		args := []string{"clone", "--depth", "1", "--quiet"}
		// `git clone --branch` accepts branches and tags, never raw commit SHAs.
		// Commit-pinned URLs (#<40-char-sha>) clone the default branch and then
		// fetch + checkout the exact SHA below.
		if ref != "" && !refIsCommit {
			args = append(args, "--branch", ref)
		}
		// "--" ends option parsing so the repository URL can never be
		// interpreted as a git option such as --upload-pack.
		args = append(args, "--", repo, tmpDir)

		cmd := gitCmd(ctx, args...)
		if out, err := cmd.CombinedOutput(); err != nil {
			_ = os.RemoveAll(tmpDir)
			msg := strings.TrimSpace(string(out))
			if msg != "" {
				return "", "", noop, fmt.Errorf("clone overlay %q: %w: %s", source, err, msg)
			}
			return "", "", noop, fmt.Errorf("clone overlay %q: %w", source, err)
		}
		commit := gitHead(tmpDir)
		if commit == "" {
			_ = os.RemoveAll(tmpDir)
			return "", "", noop, fmt.Errorf("clone overlay %q: could not resolve HEAD commit SHA", source)
		}

		// The pin is authoritative: on a cache miss the clone holds the branch
		// HEAD, which may have moved since the lockfile was written. Fetch and
		// check out the pinned SHA instead — a plain sync/status must never move
		// the lockfile. An unreachable pinned SHA is an error, not a silent
		// upgrade to the latest commit. Also applies when the URL itself pins
		// a raw commit SHA (#<sha>).
		targetCommit := pinnedCommit
		if refIsCommit {
			targetCommit = ref
		}
		if (!refresh || refIsCommit) && targetCommit != "" && commit != targetCommit {
			// Defense in depth: the pin must be a plain commit SHA — never an
			// option like --upload-pack=<cmd> — and "--" ends option parsing.
			if !lockfile.ValidCommit(targetCommit) {
				_ = os.RemoveAll(tmpDir)
				return "", "", noop, fmt.Errorf("overlay %q: pinned commit %q is not a valid commit SHA; refusing to pass it to git", source, targetCommit)
			}
			fetch := gitCmd(ctx, "-C", tmpDir, "fetch", "--depth", "1", "--quiet", "origin", "--", targetCommit)
			if out, err := fetch.CombinedOutput(); err != nil {
				_ = os.RemoveAll(tmpDir)
				return "", "", noop, fmt.Errorf("overlay %q: pinned commit %s is not reachable (HEAD is %s): %w: %s",
					source, targetCommit, commit, err, strings.TrimSpace(string(out)))
			}
			checkout := gitCmd(ctx, "-C", tmpDir, "checkout", "--quiet", targetCommit)
			if out, err := checkout.CombinedOutput(); err != nil {
				_ = os.RemoveAll(tmpDir)
				return "", "", noop, fmt.Errorf("overlay %q: checkout pinned commit %s: %w: %s",
					source, targetCommit, err, strings.TrimSpace(string(out)))
			}
			commit = gitHead(tmpDir)
			if commit != targetCommit {
				_ = os.RemoveAll(tmpDir)
				return "", "", noop, fmt.Errorf("overlay %q: pinned commit %s resolved to %s; refusing to move the pin", source, targetCommit, commit)
			}
		}

		if requireSigned {
			if err := verifyCommitSignature(tmpDir, source, commit, timeout); err != nil {
				_ = os.RemoveAll(tmpDir)
				return "", "", noop, err
			}
		}

		cacheDir := CacheDir(source, commit)
		writeOverlayCacheMarker(tmpDir, source, commit)
		// Publish the fresh clone into the persistent cache (atomic on POSIX;
		// on Windows the old cache dir is removed first). If another process
		// already populated the exact immutable (source, commit) entry, reuse it
		// instead of deleting it out from under concurrent readers.
		if info, err := os.Stat(cacheDir); err == nil && info.IsDir() && gitHead(cacheDir) == commit {
			_ = os.RemoveAll(tmpDir)
			return cacheDir, commit, noop, nil
		}
		if err := os.MkdirAll(filepath.Dir(cacheDir), 0o755); err != nil {
			return tmpDir, commit, func() { _ = os.RemoveAll(tmpDir) }, nil
		}
		// Try publishing directly first so a concurrent process's valid cache
		// entry is never deleted out from under it. If Rename fails because
		// cacheDir already exists, reuse it when its HEAD matches; only replace
		// a stale or corrupt directory.
		if err := manifest.RenameWithRetry(tmpDir, cacheDir); err != nil {
			if info, statErr := os.Stat(cacheDir); statErr == nil && info.IsDir() && gitHead(cacheDir) == commit {
				_ = os.RemoveAll(tmpDir)
				return cacheDir, commit, noop, nil
			}
			_ = os.RemoveAll(cacheDir)
			if err := manifest.RenameWithRetry(tmpDir, cacheDir); err != nil {
				// Cache is best-effort: fall back to the temp copy.
				return tmpDir, commit, func() { _ = os.RemoveAll(tmpDir) }, nil
			}
		}
		return cacheDir, commit, noop, nil
	}

	if filepath.IsAbs(source) {
		return source, "", noop, nil
	}
	candidate := filepath.Join(targetDir, source)
	if info, err := os.Stat(candidate); err == nil && info.IsDir() {
		return candidate, "", noop, nil
	}
	return source, "", noop, nil
}

// IsCached reports whether a cached clone for (source, commit) exists locally
// and its HEAD matches commit.
func IsCached(source, commit string) bool {
	if source == "" || commit == "" || !isGitOverlaySource(source) {
		return false
	}
	cacheDir := CacheDir(source, commit)
	info, err := os.Stat(cacheDir)
	if err != nil || !info.IsDir() {
		return false
	}
	return gitHead(cacheDir) == commit
}

// RemoteHead queries the upstream Git repository for the current commit SHA of
// source (or its `#ref` branch/tag) via read-only `git ls-remote`. It never
// creates temp directories, touches the cache, or modifies the lockfile.
func RemoteHead(source string, timeout time.Duration) (string, error) {
	source = strings.TrimSpace(source)
	if !isGitOverlaySource(source) {
		return "", fmt.Errorf("overlay %q is not a Git repository source", source)
	}
	repo, ref := splitOverlayRef(source)
	if err := validateOverlayRef(repo, ref); err != nil {
		return "", err
	}
	if timeout <= 0 {
		timeout = DefaultGitTimeout
	}

	// A source pinned directly to a 40-char commit SHA (#<sha>) never moves:
	// verify the remote is reachable and return that SHA.
	if ref != "" && lockfile.ValidCommit(ref) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		cmd := gitCmd(ctx, "ls-remote", "--", repo, "HEAD")
		if out, err := cmd.CombinedOutput(); err != nil {
			msg := strings.TrimSpace(string(out))
			if msg != "" {
				return "", fmt.Errorf("query upstream overlay %q: %w: %s", source, err, msg)
			}
			return "", fmt.Errorf("query upstream overlay %q: %w", source, err)
		}
		return strings.ToLower(ref), nil
	}

	target := "HEAD"
	if ref != "" {
		target = ref
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// "--" ends option parsing so repo/ref can never be parsed as git flags.
	// Query exact branch/tag refs when a short ref name is given so a branch
	// like "main" cannot match an unrelated "refs/heads/feature/main".
	lsArgs := []string{"ls-remote", "--", repo}
	if ref == "" || strings.HasPrefix(ref, "refs/") {
		lsArgs = append(lsArgs, target)
		if ref != "" {
			lsArgs = append(lsArgs, target+"^{}")
		}
	} else {
		lsArgs = append(lsArgs, "refs/heads/"+ref, "refs/tags/"+ref, "refs/tags/"+ref+"^{}")
	}
	cmd := gitCmd(ctx, lsArgs...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return "", fmt.Errorf("query upstream overlay %q: %w: %s", source, err, msg)
		}
		return "", fmt.Errorf("query upstream overlay %q: %w", source, err)
	}

	// Annotated tags emit both `<tag-sha> refs/tags/<ref>` and
	// `<commit-sha> refs/tags/<ref>^{}`. Prefer an exact branch match when
	// present (matching `git clone --branch`), otherwise the peeled tag SHA,
	// otherwise the first matching ref.
	var branchSHA, peeledTagSHA, firstSHA string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 1 || !lockfile.ValidCommit(fields[0]) {
			continue
		}
		sha := strings.ToLower(fields[0])
		if firstSHA == "" {
			firstSHA = sha
		}
		if len(fields) >= 2 {
			refName := fields[1]
			switch {
			case ref != "" && refName == "refs/heads/"+ref:
				branchSHA = sha
			case strings.HasSuffix(refName, "^{}"):
				peeledTagSHA = sha
			}
		}
	}
	switch {
	case branchSHA != "":
		return branchSHA, nil
	case peeledTagSHA != "":
		return peeledTagSHA, nil
	case firstSHA != "":
		return firstSHA, nil
	}
	return "", fmt.Errorf("overlay %q: could not resolve upstream commit for %q", source, target)
}
