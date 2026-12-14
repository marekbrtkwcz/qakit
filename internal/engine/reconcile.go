package engine

import (
	"bytes"
	"encoding/json"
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
	Overlay      string
	Modules      []string
	Adapters     []string
	DryRun       bool
	Force        bool
	GoModule     string
	QakitVersion string
	Prev         *manifest.Manifest // nil when no .qakit.json exists yet
	// OverlayApprover approves fetching the overlay source before it is cloned/read.
	OverlayApprover OverlayApprover
	// OverlayCommit is the commit SHA pinned by the overlay lockfile (manifest
	// field as fallback); the overlay cache is reused offline only when it
	// matches.
	OverlayCommit string
	// ResolvedOverlayDir optionally supplies an already-resolved overlay
	// checkout directory (used by OverlayUpdate so cache fallback never
	// triggers a second clone or a second approval prompt).
	ResolvedOverlayDir string
	// OverlayRequireSigned enforces `git verify-commit` on the remote overlay
	// commit (even on the first init before .qakit.json exists) and records
	// overlayRequireSigned: true in the manifest.
	OverlayRequireSigned bool
	// QuietStarterDrift silences the "starter file differs from the template"
	// warning. Routine maintenance (sync, remove) must not re-warn about every
	// ordinary user edit to starter files like package.json — that is noise.
	// Init and add keep the warning because it tells the user what to merge.
	QuietStarterDrift bool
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

	// Downgrade guard lives here (not per-command) so init, sync, add, and
	// remove are all covered: an older binary must never reconcile a manifest
	// written by a newer qakit.
	if err := assertNotDowngrade(in.Prev, in.QakitVersion, in.Force); err != nil {
		return reconcileOutput{}, err
	}

	adapterNames, modules, paths, byPath, overlayCommit, err := renderPlannedFilesForDirWithResolved(in.Dir, in.Preset, in.Modules, in.Adapters, in.GoModule, in.Overlay, in.OverlayApprover, in.OverlayCommit, in.OverlayRequireSigned, in.ResolvedOverlayDir)
	if err != nil {
		return reconcileOutput{}, err
	}

	// Shared drift classification (the same one Status and Diff report), mapped
	// here onto concrete write/skip actions.
	var prevForDrift manifest.Manifest
	if in.Prev != nil {
		prevForDrift = *in.Prev
	}
	entries, err := computeDrift(in.Dir, paths, byPath, prevForDrift)
	if err != nil {
		return reconcileOutput{}, err
	}

	var prevVerify *manifest.VerifyConfig
	var prevAudit *manifest.AuditConfig
	requireSigned := in.OverlayRequireSigned
	if in.Prev != nil {
		prevVerify = in.Prev.Verify
		prevAudit = in.Prev.Audit
		requireSigned = requireSigned || in.Prev.OverlayRequireSigned
	}
	next := manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  in.QakitVersion,
		Preset:        in.Preset,
		Overlay:       in.Overlay,
		OverlayCommit: overlayCommit,
		Modules:       modules,
		Adapters:      adapterNames,
		Verify:        prevVerify,
		Audit:         prevAudit,
		Files:         map[string]manifest.FileEntry{},
		// Repository policy, edited by hand: carried over like verify.gates.
		OverlayRequireSigned: requireSigned,
	}
	// Hand-edited repository policy that lives in the manifest but is not
	// reconciled from the bundle: workspaces globs and the monorepo "extends"
	// link must survive sync (regression: sync used to silently drop both).
	if in.Prev != nil {
		next.Workspaces = in.Prev.Workspaces
		next.Extends = in.Prev.Extends
	}

	var (
		results         = make([]FileResult, 0, len(entries))
		writes          []pendingWrite
		removals        []string
		conflicts       int
		warnings        []string
		skippedExisting []string
	)

	for _, e := range entries {
		plannedHash := contentHash(e.Planned)
		diskHash := contentHash(e.Disk)

		var action Action
		var recorded string

		switch {
		case e.State == StatusMissing:
			action, recorded = ActionCreate, plannedHash
		case e.State == StatusOK && !e.Exists:
			// Repository-owned starter/overlay was intentionally deleted by the user; never recreate it.
			action, recorded = ActionSkipUnmanaged, e.PrevSHA
		case e.SameContent:
			action, recorded = ActionUnchanged, plannedHash
		case !e.Managed:
			// Repository-owned files (AGENTS.md, CLAUDE.md, GEMINI.md, starter templates) are never overwritten.
			action, recorded = ActionSkipUnmanaged, diskHash
			if w := overlayReferenceWarning(e.RelPath, e.Disk); w != "" {
				warnings = append(warnings, w)
			} else if !isOverlayPath(e.RelPath) {
				skippedExisting = append(skippedExisting, e.RelPath)
			}
		case e.State == StatusOutdated:
			// Disk matches what qakit last wrote: safe clean update.
			action, recorded = ActionUpdate, plannedHash
		case in.Force:
			action, recorded = ActionOverwrite, plannedHash
		case e.Tracked:
			// Locally modified managed file: keep previous digest so drift stays visible.
			action, recorded = ActionConflictSkip, e.PrevSHA
			conflicts++
		default:
			// Pre-existing foreign file qakit never wrote. Record qakit's intended digest so
			// status reports it as modified and sync never silently "updates" over it.
			action, recorded = ActionSkipExists, plannedHash
			conflicts++
		}

		fullPath, err := safeJoin(in.Dir, e.RelPath)
		if err != nil {
			return reconcileOutput{}, err
		}
		if action == ActionCreate || action == ActionUpdate || action == ActionOverwrite {
			writes = append(writes, pendingWrite{fullPath: fullPath, relPath: e.RelPath, content: e.Planned})
		}

		next.Files[e.RelPath] = manifest.FileEntry{SHA256: recorded, Managed: e.Managed}
		results = append(results, FileResult{Path: e.RelPath, Action: action, Managed: e.Managed})
	}

	if w := existingStarterWarning(skippedExisting); w != "" && !in.QuietStarterDrift {
		warnings = append(warnings, w)
	}

	// Orphans: tracked by the previous manifest but no longer produced by the current preset/modules/adapters.
	planned := make(map[string]bool, len(paths))
	for _, p := range paths {
		planned[p] = true
	}
	for _, relPath := range orphanPaths(prevForDrift, planned) {
		entry := prevForDrift.Files[relPath]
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
			if err := manifest.WriteFileAtomic(w.fullPath, w.content, fileModeForPath(w.relPath)); err != nil {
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
		if err := WriteOverlayLock(in.Dir, next.Overlay, next.OverlayCommit); err != nil {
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

// fileModeForPath returns executable permissions (0o755) for managed shell
// scripts and Git hooks, and 0o644 for all other files.
func fileModeForPath(relPath string) os.FileMode {
	if strings.HasPrefix(relPath, ".githooks/") || strings.HasSuffix(relPath, ".sh") {
		return 0o755
	}
	return 0o644
}

// isOverlayPath reports whether a repository-owned path is a client context
// overlay (AGENTS.md and friends) rather than a preset starter file.
func isOverlayPath(relPath string) bool {
	switch relPath {
	case "AGENTS.md", "CLAUDE.md", "GEMINI.md", ".github/copilot-instructions.md", ".claude/settings.json":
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
	case ".claude/settings.json":
		return settingsHooksWarning(disk)
	}
	return ""
}

// hookCommandEntry mirrors one Claude Code hooks entry in .claude/settings.json.
type hookCommandEntry struct {
	Matcher string `json:"matcher"`
	Hooks   []struct {
		Type    string `json:"type"`
		Command string `json:"command"`
	} `json:"hooks"`
}

// settingsHooksWarning verifies that the repo-owned .claude/settings.json still
// wires the qakit hooks. A "hooks" key alone is not enough: custom or generated
// settings can silently drop the qakit entries and disable the QA gates.
func settingsHooksWarning(disk []byte) string {
	var s struct {
		Hooks struct {
			PreToolUse []hookCommandEntry `json:"PreToolUse"`
			Stop       []hookCommandEntry `json:"Stop"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(disk, &s); err != nil {
		return ".claude/settings.json is not valid JSON; fix it so Claude Code can load the qakit hooks"
	}
	killSwitchMatcher := ""
	for _, e := range s.Hooks.PreToolUse {
		for _, h := range e.Hooks {
			if strings.Contains(h.Command, "block-heavy-k6.sh") && e.Matcher != "" {
				killSwitchMatcher = e.Matcher
			}
		}
	}
	hasKillSwitch := killSwitchMatcher != "" || hookEntriesContain(s.Hooks.PreToolUse, "block-heavy-k6.sh")
	hasGates := hookEntriesContain(s.Hooks.Stop, "qa-gates.sh")
	switch {
	case !hasKillSwitch && !hasGates:
		return ".claude/settings.json has a hooks block without the qakit hooks; merge the PreToolUse block-heavy-k6.sh and Stop qa-gates.sh entries from the +hooks module so Claude Code enforces the QA gates"
	case !hasKillSwitch:
		return ".claude/settings.json is missing the PreToolUse block-heavy-k6.sh hook; the k6 kill switch is silently disabled. Merge it from the +hooks module"
	case !hasGates:
		return ".claude/settings.json is missing the Stop qa-gates.sh hook; the Stop gates are silently disabled. Merge it from the +hooks module"
	case killSwitchMatcher != "" && !strings.Contains(killSwitchMatcher, "mcp__k6__"):
		// The file is repo-owned and never overwritten, so an old matcher
		// (e.g. plain "Bash" from before PowerShell/k6-MCP coverage) survives
		// upgrades and silently weakens the kill switch.
		return fmt.Sprintf(".claude/settings.json wires block-heavy-k6.sh with matcher %q, which covers only some tools; update it to \"Bash|PowerShell|mcp__k6__.*\" so PowerShell and k6 MCP calls are also blocked", killSwitchMatcher)
	}
	return ""
}

func hookEntriesContain(entries []hookCommandEntry, script string) bool {
	for _, e := range entries {
		for _, h := range e.Hooks {
			if strings.Contains(h.Command, script) {
				return true
			}
		}
	}
	return false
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
//
// It also rejects a symbolic link at any existing component below dir: a
// cloned repository whose `.claude` (or any parent of a managed file) links
// to e.g. ~/.config would otherwise make init/sync write and remove files
// outside the repository, and status/diff read them. dir itself may be a
// symlink (e.g. /home -> /var/home); only components inside it are checked.
// Missing components are fine: MkdirAll creates real directories for them.
func safeJoin(dir, relPath string) (string, error) {
	native := filepath.FromSlash(relPath)
	if !filepath.IsLocal(native) {
		return "", fmt.Errorf("refusing unsafe path %q in %s", relPath, manifest.FileName)
	}
	native = filepath.Clean(native)
	if native == "." || !filepath.IsLocal(native) {
		return "", fmt.Errorf("refusing unsafe path %q in %s", relPath, manifest.FileName)
	}
	cur := dir
	for _, part := range strings.Split(native, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("inspect %s: %w", relPath, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			rel, _ := filepath.Rel(dir, cur)
			return "", fmt.Errorf("refusing to follow symbolic link %q for managed path %q: it could point outside the repository; replace it with a real directory or file", filepath.ToSlash(rel), relPath)
		}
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
