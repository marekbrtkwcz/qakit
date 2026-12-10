package engine

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// DefaultQakitVersion is recorded in .qakit.json when the caller does not supply a version.
const DefaultQakitVersion = "dev"

// reconcileInput describes the desired state that Init, Sync, and Add converge the target directory to.
type reconcileInput struct {
	Dir          string
	Preset       string
	Modules      []string
	Adapters     []string
	DryRun       bool
	Force        bool
	GoModule     string
	QakitVersion string
	Prev         *manifest.Manifest // nil when no .qakit.json exists yet
}

// reconcileOutput summarizes the planned (or applied) actions.
type reconcileOutput struct {
	Adapters  []string
	Modules   []string
	Files     []FileResult
	Conflicts int
	Warnings  []string
}

type pendingWrite struct {
	fullPath string
	relPath  string
	content  []byte
}

// reconcile is the single plan+apply engine shared by Init, Sync, and Add.
// It plans every action first (reading disk only), then applies writes, removals,
// and finally the manifest, so read errors never leave a half-written state.
func reconcile(in reconcileInput) (reconcileOutput, error) {
	if in.Dir == "" {
		in.Dir = "."
	}
	if in.QakitVersion == "" {
		in.QakitVersion = DefaultQakitVersion
	}

	adapterNames, modules, paths, byPath, err := renderPlannedFilesForDir(in.Dir, in.Preset, in.Modules, in.Adapters, in.GoModule)
	if err != nil {
		return reconcileOutput{}, err
	}

	prevFiles := map[string]manifest.FileEntry{}
	if in.Prev != nil && in.Prev.Files != nil {
		prevFiles = in.Prev.Files
	}

	next := manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  in.QakitVersion,
		Preset:        in.Preset,
		Modules:       modules,
		Adapters:      adapterNames,
		Files:         map[string]manifest.FileEntry{},
	}

	var (
		results         = make([]FileResult, 0, len(paths))
		writes          []pendingWrite
		removals        []string
		conflicts       int
		warnings        []string
		skippedExisting []string
	)

	for _, relPath := range paths {
		pf := byPath[relPath]
		fullPath := filepath.Join(in.Dir, filepath.FromSlash(relPath))

		disk, exists, err := readIfExists(fullPath)
		if err != nil {
			return reconcileOutput{}, fmt.Errorf("read %s: %w", relPath, err)
		}

		prevEntry, tracked := prevFiles[relPath]
		plannedHash := contentHash(pf.Content)

		var action Action
		var recorded string

		switch {
		case !exists && !pf.Managed && tracked:
			// Repository-owned starter/overlay was intentionally deleted by the user; never recreate it.
			action, recorded = ActionSkipUnmanaged, prevEntry.SHA256
		case !exists:
			action, recorded = ActionCreate, plannedHash
		case sameContent(disk, pf.Content):
			action, recorded = ActionUnchanged, plannedHash
		case !pf.Managed:
			// Repository-owned files (AGENTS.md, CLAUDE.md, GEMINI.md, starter templates) are never overwritten.
			action, recorded = ActionSkipUnmanaged, contentHash(disk)
			if w := overlayReferenceWarning(relPath, disk); w != "" {
				warnings = append(warnings, w)
			} else if !isOverlayPath(relPath) {
				skippedExisting = append(skippedExisting, relPath)
			}
		case tracked && contentHash(disk) == prevEntry.SHA256:
			// Disk matches what qakit last wrote: safe clean update.
			action, recorded = ActionUpdate, plannedHash
		case in.Force:
			action, recorded = ActionOverwrite, plannedHash
		case tracked:
			// Locally modified managed file: keep previous digest so drift stays visible.
			action, recorded = ActionConflictSkip, prevEntry.SHA256
			conflicts++
		default:
			// Pre-existing foreign file qakit never wrote. Record qakit's intended digest so
			// status reports it as modified and sync never silently "updates" over it.
			action, recorded = ActionSkipExists, plannedHash
			conflicts++
		}

		if action == ActionCreate || action == ActionUpdate || action == ActionOverwrite {
			writes = append(writes, pendingWrite{fullPath: fullPath, relPath: relPath, content: pf.Content})
		}

		next.Files[relPath] = manifest.FileEntry{SHA256: recorded, Managed: pf.Managed}
		results = append(results, FileResult{Path: relPath, Action: action, Managed: pf.Managed})
	}

	if w := existingStarterWarning(skippedExisting); w != "" {
		warnings = append(warnings, w)
	}

	// Orphans: tracked by the previous manifest but no longer produced by the current preset/modules/adapters.
	planned := make(map[string]bool, len(paths))
	for _, p := range paths {
		planned[p] = true
	}
	orphans := make([]string, 0)
	for relPath := range prevFiles {
		if !planned[relPath] {
			orphans = append(orphans, relPath)
		}
	}
	sort.Strings(orphans)

	for _, relPath := range orphans {
		entry := prevFiles[relPath]
		fullPath, err := safeJoin(in.Dir, relPath)
		if err != nil {
			return reconcileOutput{}, err
		}

		disk, exists, err := readIfExists(fullPath)
		if err != nil {
			return reconcileOutput{}, fmt.Errorf("read %s: %w", relPath, err)
		}

		var action Action
		switch {
		case !exists, !entry.Managed:
			// Missing on disk, or repository-owned: drop from manifest, never delete.
			action = ActionUntrack
		case contentHash(disk) == entry.SHA256 || in.Force:
			action = ActionRemove
			removals = append(removals, fullPath)
		default:
			// Locally edited orphan: keep file and tracking until the user decides (--force removes).
			action = ActionConflictSkip
			next.Files[relPath] = entry
			conflicts++
		}
		results = append(results, FileResult{Path: relPath, Action: action, Managed: entry.Managed})
	}

	if !in.DryRun {
		if err := os.MkdirAll(in.Dir, 0o755); err != nil {
			return reconcileOutput{}, fmt.Errorf("mkdir target dir: %w", err)
		}
		for _, w := range writes {
			if err := os.MkdirAll(filepath.Dir(w.fullPath), 0o755); err != nil {
				return reconcileOutput{}, fmt.Errorf("mkdir for %s: %w", w.relPath, err)
			}
			if err := manifest.WriteFileAtomic(w.fullPath, w.content, 0o644); err != nil {
				return reconcileOutput{}, fmt.Errorf("write %s: %w", w.relPath, err)
			}
		}
		for _, fullPath := range removals {
			if err := os.Remove(fullPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return reconcileOutput{}, fmt.Errorf("remove %s: %w", fullPath, err)
			}
			pruneEmptyDirs(in.Dir, filepath.Dir(fullPath))
		}
		if err := manifest.Save(in.Dir, next); err != nil {
			return reconcileOutput{}, err
		}
	}

	return reconcileOutput{
		Adapters:  adapterNames,
		Modules:   modules,
		Files:     results,
		Conflicts: conflicts,
		Warnings:  warnings,
	}, nil
}

// isOverlayPath reports whether a repository-owned path is a client context
// overlay (AGENTS.md and friends) rather than a preset starter file.
func isOverlayPath(relPath string) bool {
	switch relPath {
	case "AGENTS.md", "CLAUDE.md", "GEMINI.md", ".github/copilot-instructions.md":
		return true
	}
	return false
}

// existingStarterWarning warns when preset starter files (e.g. package.json,
// tsconfig.json) already existed with different content: qakit leaves them
// untouched, so dependencies and scripts must be merged manually.
func existingStarterWarning(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	sort.Strings(paths)
	listed := paths
	if len(listed) > 8 {
		listed = listed[:8]
		listed = append(listed, fmt.Sprintf("... and %d more", len(paths)-8))
	}
	return fmt.Sprintf(
		"%d starter file(s) already existed with different content and were left untouched (%s); merge missing dependencies, scripts, and configuration from the preset manually",
		len(paths), strings.Join(listed, ", "),
	)
}

// overlayReferenceWarning warns when a repository-owned CLAUDE.md or GEMINI.md
// exists without referencing AGENTS.md, without reporting false drift or overwriting it.
func overlayReferenceWarning(relPath string, disk []byte) string {
	switch relPath {
	case "CLAUDE.md":
		if !bytes.Contains(disk, []byte("AGENTS.md")) {
			return "CLAUDE.md exists without referencing AGENTS.md; add '@AGENTS.md' so Claude Code loads project rules"
		}
	case "GEMINI.md":
		if !bytes.Contains(disk, []byte("AGENTS.md")) {
			return "GEMINI.md exists without referencing AGENTS.md; add '@./AGENTS.md' so Gemini CLI loads project rules"
		}
	case ".github/copilot-instructions.md":
		if !bytes.Contains(disk, []byte("AGENTS.md")) {
			return ".github/copilot-instructions.md exists without referencing AGENTS.md; link '../AGENTS.md' so GitHub Copilot loads project rules"
		}
	}
	return ""
}

// normalizeEOL converts CRLF to LF so Git autocrlf checkouts on Windows never register as drift.
func normalizeEOL(b []byte) []byte {
	if !bytes.Contains(b, []byte("\r\n")) {
		return b
	}
	return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
}

// contentHash returns the line-ending-insensitive SHA-256 digest recorded in .qakit.json.
func contentHash(b []byte) string {
	return manifest.SHA256Hex(normalizeEOL(b))
}

func sameContent(a, b []byte) bool {
	return bytes.Equal(normalizeEOL(a), normalizeEOL(b))
}

func readIfExists(fullPath string) ([]byte, bool, error) {
	b, err := os.ReadFile(fullPath)
	if err == nil {
		return b, true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	return nil, false, err
}

// safeJoin rejects manifest paths that are absolute or escape the target directory,
// so a tampered .qakit.json can never make sync delete files outside the repository.
func safeJoin(dir, relPath string) (string, error) {
	native := filepath.FromSlash(relPath)
	if !filepath.IsLocal(native) {
		return "", fmt.Errorf("refusing unsafe path %q in %s", relPath, manifest.FileName)
	}
	return filepath.Join(dir, native), nil
}

// pruneEmptyDirs removes now-empty parent directories up to (but excluding) root.
func pruneEmptyDirs(root, dir string) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return
	}
	for {
		dirAbs, err := filepath.Abs(dir)
		if err != nil || dirAbs == rootAbs || !strings.HasPrefix(dirAbs, rootAbs+string(filepath.Separator)) {
			return
		}
		if err := os.Remove(dirAbs); err != nil {
			return // not empty or not removable
		}
		dir = filepath.Dir(dirAbs)
	}
}
