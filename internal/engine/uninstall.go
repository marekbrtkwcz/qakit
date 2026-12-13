package engine

import (
	"bytes"
	"context"
	"encoding/json"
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
	Dir        string
	DryRun     bool
	Force      bool
	CleanHooks bool
}

// UninstallResult summarizes the planned or applied uninstall actions.
type UninstallResult struct {
	Dir             string       `json:"dir"`
	Preset          string       `json:"preset"`
	DryRun          bool         `json:"dry_run"`
	Files           []FileResult `json:"files"`
	Conflicts       int          `json:"conflicts"`
	ManifestRemoved bool         `json:"manifestRemoved"`
	HooksCleaned    []string     `json:"hooksCleaned,omitempty"`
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

	var hooksCleaned []string
	if opts.CleanHooks {
		cleaned, cleanErr := cleanUninstallHooks(opts.Dir, opts.DryRun)
		if cleanErr != nil {
			return UninstallResult{}, cleanErr
		}
		hooksCleaned = cleaned
	}

	return UninstallResult{
		Dir:             opts.Dir,
		Preset:          prev.Preset,
		DryRun:          opts.DryRun,
		Files:           results,
		Conflicts:       conflicts,
		ManifestRemoved: manifestRemoved,
		HooksCleaned:    hooksCleaned,
		Warnings:        uninstallCleanupWarnings(opts.Dir),
	}, nil
}

// cleanUninstallHooks strips qakit-managed .claude/hooks/ entries from
// .claude/settings.json (preserving all user-owned settings and hooks) and
// unsets git core.hooksPath when it points to .githooks.
func cleanUninstallHooks(dir string, dryRun bool) ([]string, error) {
	var cleaned []string

	if settingsPath, err := safeJoin(dir, ".claude/settings.json"); err == nil {
		if data, readErr := os.ReadFile(settingsPath); readErr == nil && bytes.Contains(data, []byte(".claude/hooks/")) {
			updated, changed, err := stripQakitClaudeHooks(data)
			if err != nil {
				return nil, fmt.Errorf("clean .claude/settings.json hooks: %w", err)
			}
			if changed {
				if dryRun {
					cleaned = append(cleaned, "would remove qakit hook entries from .claude/settings.json")
				} else {
					if err := manifest.WriteFileAtomic(settingsPath, updated, 0o644); err != nil {
						return nil, fmt.Errorf("write cleaned .claude/settings.json: %w", err)
					}
					cleaned = append(cleaned, "removed qakit hook entries from .claude/settings.json")
				}
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if inTree, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--is-inside-work-tree").Output(); err == nil && strings.TrimSpace(string(inTree)) == "true" {
		if rawOut, err := exec.CommandContext(ctx, "git", "-C", dir, "config", "--get", "core.hooksPath").Output(); err == nil {
			norm := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(string(rawOut))), "./"), "/")
			if norm == ".githooks" {
				if dryRun {
					cleaned = append(cleaned, "would unset git core.hooksPath (.githooks)")
				} else {
					if out, err := exec.CommandContext(ctx, "git", "-C", dir, "config", "--unset", "core.hooksPath").CombinedOutput(); err != nil {
						return nil, fmt.Errorf("unset git core.hooksPath: %s (%w)", strings.TrimSpace(string(out)), err)
					}
					cleaned = append(cleaned, "unset git core.hooksPath (.githooks)")
				}
			}
		}
	}

	return cleaned, nil
}

// stripQakitClaudeHooks removes any hook handler whose command references
// ".claude/hooks/" while preserving unrelated hooks and top-level settings.
func stripQakitClaudeHooks(raw []byte) ([]byte, bool, error) {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, false, err
	}
	hooksMap, ok := doc["hooks"].(map[string]any)
	if !ok {
		return raw, false, nil
	}
	changed := false
	for eventName, rawEntries := range hooksMap {
		entries, ok := rawEntries.([]any)
		if !ok {
			continue
		}
		var keptEntries []any
		for _, rawEntry := range entries {
			entryMap, ok := rawEntry.(map[string]any)
			if !ok {
				keptEntries = append(keptEntries, rawEntry)
				continue
			}
			innerHooks, ok := entryMap["hooks"].([]any)
			if !ok {
				keptEntries = append(keptEntries, rawEntry)
				continue
			}
			var keptInner []any
			for _, rawHook := range innerHooks {
				hookMap, ok := rawHook.(map[string]any)
				if ok {
					if cmd, ok := hookMap["command"].(string); ok && strings.Contains(cmd, ".claude/hooks/") {
						changed = true
						continue
					}
				}
				keptInner = append(keptInner, rawHook)
			}
			if len(keptInner) == 0 {
				continue
			}
			entryMap["hooks"] = keptInner
			keptEntries = append(keptEntries, entryMap)
		}
		if len(keptEntries) == 0 {
			delete(hooksMap, eventName)
		} else {
			hooksMap[eventName] = keptEntries
		}
	}
	if !changed {
		return raw, false, nil
	}
	if len(hooksMap) == 0 {
		delete(doc, "hooks")
	} else {
		doc["hooks"] = hooksMap
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, false, err
	}
	return append(out, '\n'), true, nil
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
