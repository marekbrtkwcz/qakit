package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// RemoveOptions configures detaching one or more modules from an existing repository.
type RemoveOptions struct {
	Dir          string
	Modules      []string
	DryRun       bool
	Force        bool
	QakitVersion string
	// OverlayApprover approves fetching the overlay source from .qakit.json.
	OverlayApprover OverlayApprover
}

// RemoveResult summarizes what remove planned or applied.
type RemoveResult struct {
	Dir            string       `json:"dir"`
	Preset         string       `json:"preset"`
	Modules        []string     `json:"modules"`
	RemovedModules []string     `json:"removedModules"`
	Adapters       []string     `json:"adapters"`
	DryRun         bool         `json:"dry_run"`
	Conflicts      int          `json:"conflicts"`
	Warnings       []string     `json:"warnings,omitempty"`
	Files          []FileResult `json:"files"`
}

// Remove detaches one or more modules from .qakit.json, deletes unmodified managed
// files owned exclusively by those modules, and untracks (never deletes) starter files.
func Remove(opts RemoveOptions) (RemoveResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	defer lockDir(opts.Dir)()

	toRemove := map[string]bool{}
	for _, raw := range opts.Modules {
		if norm := assets.NormalizeModuleName(raw); norm != "" {
			toRemove[norm] = true
		}
	}
	if len(toRemove) == 0 {
		return RemoveResult{}, fmt.Errorf("at least one module is required (available: %s)", strings.Join(assets.AvailableModules(), ", "))
	}

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return RemoveResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}

	attached := map[string]bool{}
	for _, m := range prev.Modules {
		attached[assets.NormalizeModuleName(m)] = true
	}

	requested := make([]string, 0, len(toRemove))
	for m := range toRemove {
		requested = append(requested, m)
	}
	sort.Strings(requested)

	removed := make([]string, 0, len(requested))
	for _, m := range requested {
		if !attached[m] {
			return RemoveResult{}, fmt.Errorf("module %q is not attached (attached: %s)", m, formatAttached(prev.Modules))
		}
		removed = append(removed, m)
	}

	remaining := make([]string, 0, len(prev.Modules))
	for _, m := range prev.Modules {
		norm := assets.NormalizeModuleName(m)
		if !toRemove[norm] {
			remaining = append(remaining, norm)
		}
	}

	var pinned string
	if strings.TrimSpace(prev.Overlay) != "" {
		var perr error
		pinned, perr = pinnedOverlayCommit(opts.Dir, &prev)
		if perr != nil {
			return RemoveResult{}, perr
		}
	}

	out, err := reconcile(reconcileInput{
		Dir:          opts.Dir,
		Preset:       prev.Preset,
		Overlay:      prev.Overlay,
		Modules:      remaining,
		Adapters:     prev.Adapters,
		DryRun:       opts.DryRun,
		Force:        opts.Force,
		QakitVersion: opts.QakitVersion,
		Prev:         &prev,

		OverlayApprover:   opts.OverlayApprover,
		OverlayCommit:     pinned,
		QuietStarterDrift: true, // maintenance operation: do not re-warn about starter-file edits
	})
	if err != nil {
		return RemoveResult{}, err
	}

	return RemoveResult{
		Dir:            opts.Dir,
		Preset:         prev.Preset,
		Modules:        out.Modules,
		RemovedModules: removed,
		Adapters:       out.Adapters,
		DryRun:         opts.DryRun,
		Conflicts:      out.Conflicts,
		Warnings:       out.Warnings,
		Files:          out.Files,
	}, nil
}

func formatAttached(mods []string) string {
	if len(mods) == 0 {
		return "none"
	}
	return strings.Join(mods, ", ")
}
