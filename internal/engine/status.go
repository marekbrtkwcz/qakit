package engine

import (
	"bytes"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/adapter"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// FileState describes the drift state of a single file relative to .qakit.json
// and the current embedded qakit assets.
type FileState string

const (
	StatusOK       FileState = "ok"
	StatusModified FileState = "modified"
	StatusMissing  FileState = "missing"
	StatusOutdated FileState = "outdated"
	StatusOrphaned FileState = "orphaned"
)

// StatusFile records the drift state for a single tracked path.
type StatusFile struct {
	Path    string    `json:"path"`
	State   FileState `json:"state"`
	Managed bool      `json:"managed"`
}

// StatusOptions configures the read-only status check.
type StatusOptions struct {
	Dir string
	// QakitVersion is the running binary's version, used to warn when the
	// manifest was written by a newer qakit. Empty skips the check.
	QakitVersion string
	// OverlayApprover approves fetching the overlay source from .qakit.json.
	OverlayApprover OverlayApprover
}

// StatusResult summarizes drift across all files expected by .qakit.json.
type StatusResult struct {
	Dir          string       `json:"dir"`
	Preset       string       `json:"preset"`
	Modules      []string     `json:"modules,omitempty"`
	Adapters     []string     `json:"adapters"`
	QakitVersion string       `json:"qakitVersion"`
	Files        []StatusFile `json:"files"`
	OK           int          `json:"ok"`
	Modified     int          `json:"modified"`
	Missing      int          `json:"missing"`
	Outdated     int          `json:"outdated"`
	Orphaned     int          `json:"orphaned"`
	Warnings     []string     `json:"warnings,omitempty"`
	// Inheritance is the provenance report of a workspace with "extends":
	// where the effective verify gates and audit excludes come from.
	Inheritance *manifest.Inheritance `json:"inheritance,omitempty"`
}

// HasDrift reports whether any expected file is modified, outdated, missing, or orphaned.
func (r StatusResult) HasDrift() bool {
	return r.Modified > 0 || r.Missing > 0 || r.Outdated > 0 || r.Orphaned > 0
}

// Status inspects the target directory against .qakit.json and current embedded
// assets without modifying any files on disk.
func Status(opts StatusOptions) (StatusResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	defer lockDir(opts.Dir)()

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return StatusResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}

	var pinned string
	if strings.TrimSpace(prev.Overlay) != "" {
		var perr error
		pinned, perr = pinnedOverlayCommit(opts.Dir, &prev)
		if perr != nil {
			return StatusResult{}, perr
		}
	}

	adapterNames, modules, paths, byPath, _, err := renderPlannedFilesForDir(opts.Dir, prev.Preset, prev.Modules, prev.Adapters, "", prev.Overlay, opts.OverlayApprover, pinned)
	if err != nil {
		return StatusResult{}, err
	}

	res := StatusResult{
		Dir:          opts.Dir,
		Preset:       prev.Preset,
		Modules:      modules,
		Adapters:     adapterNames,
		QakitVersion: prev.QakitVersion,
		Files:        make([]StatusFile, 0, len(paths)),
	}
	if w := newerManifestWarning(&prev, opts.QakitVersion); w != "" {
		res.Warnings = append(res.Warnings, w)
	}
	// The provenance report: only a workspace that opted into "extends"
	// carries it, so plain repositories see no noise.
	if strings.TrimSpace(prev.Extends) != "" {
		inh, ierr := manifest.ResolveInheritance(opts.Dir)
		if ierr != nil {
			return StatusResult{}, ierr
		}
		res.Inheritance = &inh
	}

	entries, err := computeDrift(opts.Dir, paths, byPath, prev)
	if err != nil {
		return StatusResult{}, err
	}
	for _, e := range entries {
		switch e.State {
		case StatusOK:
			res.OK++
		case StatusMissing:
			res.Missing++
		case StatusOutdated:
			res.Outdated++
		case StatusModified:
			res.Modified++
		case StatusOrphaned:
			res.Orphaned++
		}
		if !e.Managed && e.Exists {
			if w := overlayReferenceWarning(e.RelPath, e.Disk); w != "" {
				res.Warnings = append(res.Warnings, w)
			}
		}
		res.Files = append(res.Files, StatusFile{Path: e.RelPath, State: e.State, Managed: e.Managed})
	}

	planned := make(map[string]bool, len(paths))
	for _, p := range paths {
		planned[p] = true
	}
	for _, relPath := range orphanPaths(prev, planned) {
		res.Orphaned++
		res.Files = append(res.Files, StatusFile{Path: relPath, State: StatusOrphaned, Managed: prev.Files[relPath].Managed})
	}

	return res, nil
}

// renderPlannedFilesForDir loads the preset and module bundle (plus optional
// external team overlay), resolves adapters, substitutes project/module
// placeholders in starter files, deduplicates shared paths, and returns sorted
// target paths. All content is normalized to LF.
func renderPlannedFilesForDir(dir, preset string, requestedModules []string, requestedAdapters []string, explicitGoModule, overlay string, approver OverlayApprover, pinnedCommit string) ([]string, []string, []string, map[string]adapter.PlannedFile, string, error) {
	return renderPlannedFilesForDirWithPolicy(dir, preset, requestedModules, requestedAdapters, explicitGoModule, overlay, approver, pinnedCommit, false)
}

func renderPlannedFilesForDirWithPolicy(dir, preset string, requestedModules []string, requestedAdapters []string, explicitGoModule, overlay string, approver OverlayApprover, pinnedCommit string, forceRequireSigned bool) ([]string, []string, []string, map[string]adapter.PlannedFile, string, error) {
	return renderPlannedFilesForDirWithResolved(dir, preset, requestedModules, requestedAdapters, explicitGoModule, overlay, approver, pinnedCommit, forceRequireSigned, "")
}

func renderPlannedFilesForDirWithResolved(dir, preset string, requestedModules []string, requestedAdapters []string, explicitGoModule, overlay string, approver OverlayApprover, pinnedCommit string, forceRequireSigned bool, resolvedOverlayDir string) ([]string, []string, []string, map[string]adapter.PlannedFile, string, error) {
	bundle, err := assets.LoadBundle(preset, requestedModules...)
	if err != nil {
		return nil, nil, nil, nil, "", err
	}
	overlayCommit := ""
	if overlay != "" {
		if resolvedOverlayDir != "" {
			overlayCommit = pinnedCommit
			if err := assets.ApplyOverlayDir(&bundle, resolvedOverlayDir); err != nil {
				return nil, nil, nil, nil, "", err
			}
		} else {
			// Approval is enforced inside resolveOverlayDirPinnedWithPolicy, and only when a
			// network fetch is actually needed: a warm cache at the pinned commit
			// resolves offline without any consent (CI, git hooks).
			overlayDir, commit, cleanup, err := resolveOverlayDirPinnedWithPolicy(dir, overlay, pinnedCommit, false, forceRequireSigned, defaultOverlayGitTimeout, approver)
			if err != nil {
				return nil, nil, nil, nil, "", err
			}
			defer cleanup()
			overlayCommit = commit
			if err := assets.ApplyOverlayDir(&bundle, overlayDir); err != nil {
				return nil, nil, nil, nil, "", err
			}
		}
	}

	adapters, err := adapter.Resolve(requestedAdapters)
	if err != nil {
		return nil, nil, nil, nil, "", err
	}

	vars := resolveTemplateVars(dir, explicitGoModule)
	byPath := map[string]adapter.PlannedFile{}
	addPlanned := func(pf adapter.PlannedFile, source string) error {
		pf.Path = filepath.ToSlash(pf.Path)
		// An overlay-controlled name (e.g. "../../../x" in frontmatter) must
		// never produce a planned path that escapes the target directory.
		if !filepath.IsLocal(filepath.FromSlash(pf.Path)) {
			return fmt.Errorf("refusing unsafe planned path %q (%s)", pf.Path, source)
		}
		if !pf.Managed {
			pf.Content = applyTemplateVars(pf.Content, vars)
		}
		pf.Content = normalizeEOL(pf.Content)
		if existing, ok := byPath[pf.Path]; ok {
			if !bytes.Equal(existing.Content, pf.Content) {
				return fmt.Errorf("conflicting content for %s (%s)", pf.Path, source)
			}
			return nil
		}
		byPath[pf.Path] = pf
		return nil
	}

	adapterNames := make([]string, 0, len(adapters))
	for _, a := range adapters {
		adapterNames = append(adapterNames, a.Name())
		rendered, err := a.Render(bundle)
		if err != nil {
			return nil, nil, nil, nil, "", fmt.Errorf("render adapter %s: %w", a.Name(), err)
		}
		for _, f := range rendered {
			if err := addPlanned(f, "between adapters"); err != nil {
				return nil, nil, nil, nil, "", err
			}
		}
	}

	for _, tf := range bundle.Files {
		pf := adapter.PlannedFile{Path: tf.Path, Content: tf.Content, Managed: tf.Managed}
		if err := addPlanned(pf, "between template and adapter"); err != nil {
			return nil, nil, nil, nil, "", err
		}
	}

	paths := make([]string, 0, len(byPath))
	for p := range byPath {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	return adapterNames, bundle.Modules, paths, byPath, overlayCommit, nil
}
