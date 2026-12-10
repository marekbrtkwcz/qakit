package engine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// defaultOverlayGitTimeout bounds a single `git clone` of a remote overlay.
const defaultOverlayGitTimeout = 60 * time.Second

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

// splitOverlayRef splits an optional `#branch-or-tag` suffix from a Git overlay URL.
func splitOverlayRef(source string) (repo, ref string) {
	if idx := strings.LastIndex(source, "#"); idx > 0 {
		return source[:idx], strings.TrimSpace(source[idx+1:])
	}
	return source, ""
}

// resolveOverlayDir resolves a local directory path or shallow-clones a Git
// overlay repository into a temporary directory. The caller must invoke cleanup.
func resolveOverlayDir(targetDir, source string) (string, func(), error) {
	return resolveOverlayDirWithTimeout(targetDir, source, defaultOverlayGitTimeout)
}

func resolveOverlayDirWithTimeout(targetDir, source string, timeout time.Duration) (string, func(), error) {
	noop := func() {}
	source = strings.TrimSpace(source)
	if source == "" {
		return "", noop, nil
	}

	if isGitOverlaySource(source) {
		repo, ref := splitOverlayRef(source)
		tmpDir, err := os.MkdirTemp("", "qakit-overlay-*")
		if err != nil {
			return "", noop, fmt.Errorf("create temp dir for overlay: %w", err)
		}
		cleanup := func() { _ = os.RemoveAll(tmpDir) }

		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		args := []string{"clone", "--depth", "1", "--quiet"}
		if ref != "" {
			args = append(args, "--branch", ref)
		}
		args = append(args, repo, tmpDir)

		cmd := exec.CommandContext(ctx, "git", args...)
		if out, err := cmd.CombinedOutput(); err != nil {
			cleanup()
			msg := strings.TrimSpace(string(out))
			if msg != "" {
				return "", noop, fmt.Errorf("clone overlay %q: %w: %s", source, err, msg)
			}
			return "", noop, fmt.Errorf("clone overlay %q: %w", source, err)
		}
		return tmpDir, cleanup, nil
	}

	if filepath.IsAbs(source) {
		return source, noop, nil
	}
	candidate := filepath.Join(targetDir, source)
	if info, err := os.Stat(candidate); err == nil && info.IsDir() {
		return candidate, noop, nil
	}
	return source, noop, nil
}
