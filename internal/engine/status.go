package engine

import (
	"bytes"
	"fmt"
	"path/filepath"
	"sort"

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

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return StatusResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}

	adapterNames, modules, paths, byPath, err := renderPlannedFilesForDir(opts.Dir, prev.Preset, prev.Modules, prev.Adapters, "")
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

	planned := make(map[string]bool, len(paths))
	for _, relPath := range paths {
		planned[relPath] = true
		pf := byPath[relPath]
		fullPath := filepath.Join(opts.Dir, filepath.FromSlash(relPath))

		disk, exists, err := readIfExists(fullPath)
		if err != nil {
			return StatusResult{}, fmt.Errorf("read %s: %w", relPath, err)
		}

		prevEntry, tracked := prev.Files[relPath]
		var state FileState

		switch {
		case !exists && !pf.Managed && tracked:
			// Repository-owned starter/overlay was intentionally deleted by the user.
			state = StatusOK
			res.OK++
		case !exists:
			state = StatusMissing
			res.Missing++
		case !pf.Managed:
			// Unmanaged overlays (e.g. AGENTS.md, CLAUDE.md, GEMINI.md, starter templates) are owned by the repository.
			state = StatusOK
			res.OK++
			if w := overlayReferenceWarning(relPath, disk); w != "" {
				res.Warnings = append(res.Warnings, w)
			}
		case sameContent(disk, pf.Content):
			state = StatusOK
			res.OK++
		case tracked && contentHash(disk) == prevEntry.SHA256:
			// Disk file matches what qakit last wrote, but embedded assets changed.
			state = StatusOutdated
			res.Outdated++
		default:
			// Managed file differs from both current assets and manifest digest.
			state = StatusModified
			res.Modified++
		}

		res.Files = append(res.Files, StatusFile{Path: relPath, State: state, Managed: pf.Managed})
	}

	orphans := make([]string, 0)
	for relPath := range prev.Files {
		if !planned[relPath] {
			orphans = append(orphans, relPath)
		}
	}
	sort.Strings(orphans)
	for _, relPath := range orphans {
		res.Orphaned++
		res.Files = append(res.Files, StatusFile{Path: relPath, State: StatusOrphaned, Managed: prev.Files[relPath].Managed})
	}

	return res, nil
}

// renderPlannedFilesForDir loads the preset and module bundle, resolves adapters,
// substitutes project/module placeholders in starter files, deduplicates shared paths,
// and returns sorted target paths. All content is normalized to LF.
func renderPlannedFilesForDir(dir, preset string, requestedModules []string, requestedAdapters []string, explicitGoModule string) ([]string, []string, []string, map[string]adapter.PlannedFile, error) {
	bundle, err := assets.LoadBundle(preset, requestedModules...)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	adapters, err := adapter.Resolve(requestedAdapters)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	vars := resolveTemplateVars(dir, explicitGoModule)
	byPath := map[string]adapter.PlannedFile{}
	addPlanned := func(pf adapter.PlannedFile, source string) error {
		pf.Path = filepath.ToSlash(pf.Path)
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
			return nil, nil, nil, nil, fmt.Errorf("render adapter %s: %w", a.Name(), err)
		}
		for _, f := range rendered {
			if err := addPlanned(f, "between adapters"); err != nil {
				return nil, nil, nil, nil, err
			}
		}
	}

	for _, tf := range bundle.Files {
		pf := adapter.PlannedFile{Path: tf.Path, Content: tf.Content, Managed: tf.Managed}
		if err := addPlanned(pf, "between template and adapter"); err != nil {
			return nil, nil, nil, nil, err
		}
	}

	paths := make([]string, 0, len(byPath))
	for p := range byPath {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	return adapterNames, bundle.Modules, paths, byPath, nil
}
