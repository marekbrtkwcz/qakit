package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/marekbrtkwcz/qakit/internal/lockfile"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// UninstallOptions configures removing qakit-managed files from a repository.
type UninstallOptions struct {
	Dir    string
	DryRun bool
	Force  bool
}

// UninstallResult summarizes the planned or applied uninstall actions.
type UninstallResult struct {
	Dir             string       `json:"dir"`
	Preset          string       `json:"preset"`
	DryRun          bool         `json:"dry_run"`
	Files           []FileResult `json:"files"`
	Conflicts       int          `json:"conflicts"`
	ManifestRemoved bool         `json:"manifestRemoved"`
	Warnings        []string     `json:"warnings,omitempty"`
}

// Uninstall removes qakit-managed files recorded in .qakit.json while
// preserving repository-owned local overlays (managed: false, such as AGENTS.md
// and starter templates) and locally edited managed files (unless Force is set).
// When all managed files are removed cleanly, .qakit.json and
// .qakit.overlay.lock are removed as well.
func Uninstall(opts UninstallOptions) (UninstallResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	defer lockDir(opts.Dir)()

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return UninstallResult{}, fmt.Errorf("load %s (repository is not initialized with qakit): %w", manifest.FileName, err)
	}

	paths := make([]string, 0, len(prev.Files))
	for relPath := range prev.Files {
		paths = append(paths, relPath)
	}
	sort.Strings(paths)

	results := make([]FileResult, 0, len(paths))
	var removals []string
	remaining := make(map[string]manifest.FileEntry, len(prev.Files))
	conflicts := 0

	for _, relPath := range paths {
		entry := prev.Files[relPath]
		if !entry.Managed {
			results = append(results, FileResult{Path: relPath, Action: ActionSkipUnmanaged, Managed: false})
			remaining[relPath] = entry
			continue
		}

		fullPath, err := safeJoin(opts.Dir, relPath)
		if err != nil {
			return UninstallResult{}, err
		}
		disk, readErr := os.ReadFile(fullPath)
		if errors.Is(readErr, os.ErrNotExist) {
			results = append(results, FileResult{Path: relPath, Action: ActionUntrack, Managed: true})
			continue
		}
		if readErr != nil {
			return UninstallResult{}, fmt.Errorf("read %s: %w", relPath, readErr)
		}

		if contentHash(disk) == entry.SHA256 || opts.Force {
			results = append(results, FileResult{Path: relPath, Action: ActionRemove, Managed: true})
			removals = append(removals, fullPath)
			continue
		}

		results = append(results, FileResult{Path: relPath, Action: ActionConflictSkip, Managed: true})
		remaining[relPath] = entry
		conflicts++
	}

	manifestRemoved := false
	if !opts.DryRun {
		for _, fullPath := range removals {
			if err := os.Remove(fullPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return UninstallResult{}, fmt.Errorf("remove %s: %w", fullPath, err)
			}
			pruneEmptyDirs(opts.Dir, filepath.Dir(fullPath))
		}
		if conflicts == 0 {
			if err := os.Remove(filepath.Join(opts.Dir, manifest.FileName)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return UninstallResult{}, fmt.Errorf("remove %s: %w", manifest.FileName, err)
			}
			if err := os.Remove(lockfile.Path(opts.Dir)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return UninstallResult{}, fmt.Errorf("remove %s: %w", lockfile.FileName, err)
			}
			manifestRemoved = true
		} else {
			prev.Files = remaining
			if err := manifest.Save(opts.Dir, prev); err != nil {
				return UninstallResult{}, err
			}
		}
	}

	return UninstallResult{
		Dir:             opts.Dir,
		Preset:          prev.Preset,
		DryRun:          opts.DryRun,
		Files:           results,
		Conflicts:       conflicts,
		ManifestRemoved: manifestRemoved,
		Warnings:        uninstallCleanupWarnings(opts.Dir),
	}, nil
}

// uninstallCleanupWarnings checks repository-owned config that qakit never
// deletes automatically (.claude/settings.json and git core.hooksPath) and
// warns when it still points at removed qakit hook scripts.
func uninstallCleanupWarnings(dir string) []string {
	var warnings []string

	if settingsPath, err := safeJoin(dir, ".claude/settings.json"); err == nil {
		if data, readErr := os.ReadFile(settingsPath); readErr == nil && bytes.Contains(data, []byte(".claude/hooks/")) {
			warnings = append(warnings, ".claude/settings.json is repository-owned and was preserved, but still references removed .claude/hooks/ scripts; remove the qakit entries from its \"hooks\" block so Claude Code does not error on tool calls")
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if inTree, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--is-inside-work-tree").Output(); err == nil && strings.TrimSpace(string(inTree)) == "true" {
		if rawOut, err := exec.CommandContext(ctx, "git", "-C", dir, "config", "--get", "core.hooksPath").Output(); err == nil {
			norm := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(string(rawOut))), "./"), "/")
			if norm == ".githooks" {
				warnings = append(warnings, "git core.hooksPath is still set to .githooks (whose managed scripts were removed); run 'git config --unset core.hooksPath' to restore default Git hooks")
			}
		}
	}

	return warnings
}
