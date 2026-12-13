package engine

import (
	"fmt"
	"sort"
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// AddOptions configures attaching one or more modules to an existing repository.
type AddOptions struct {
	Dir          string
	Modules      []string
	DryRun       bool
	Force        bool
	QakitVersion string
	// OverlayApprover approves fetching the overlay source from .qakit.json.
	OverlayApprover OverlayApprover
}

// AddResult summarizes what add planned or applied.
type AddResult struct {
	Dir          string       `json:"dir"`
	Preset       string       `json:"preset"`
	Modules      []string     `json:"modules"`
	AddedModules []string     `json:"addedModules"`
	Adapters     []string     `json:"adapters"`
	DryRun       bool         `json:"dry_run"`
	Conflicts    int          `json:"conflicts"`
	Warnings     []string     `json:"warnings,omitempty"`
	Files        []FileResult `json:"files"`
}

// Add attaches one or more modules to an existing .qakit.json manifest,
// renders any new/updated files with deduplication, and preserves local edits.
func Add(opts AddOptions) (AddResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	defer lockDir(opts.Dir)()

	requested := make([]string, 0, len(opts.Modules))
	for _, raw := range opts.Modules {
		if norm := assets.NormalizeModuleName(raw); norm != "" {
			requested = append(requested, norm)
		}
	}
	if len(requested) == 0 {
		return AddResult{}, fmt.Errorf("at least one module is required (available: %s)", strings.Join(assets.AvailableModules(), ", "))
	}

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return AddResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}

	existing := map[string]bool{}
	for _, m := range prev.Modules {
		existing[assets.NormalizeModuleName(m)] = true
	}

	combined := append(append([]string{}, prev.Modules...), requested...)

	var pinned string
	if strings.TrimSpace(prev.Overlay) != "" {
		var perr error
		pinned, perr = pinnedOverlayCommit(opts.Dir, &prev)
		if perr != nil {
			return AddResult{}, perr
		}
	}

	out, err := reconcile(reconcileInput{
		Dir:          opts.Dir,
		Preset:       prev.Preset,
		Overlay:      prev.Overlay,
		Modules:      combined,
		Adapters:     prev.Adapters,
		DryRun:       opts.DryRun,
		Force:        opts.Force,
		QakitVersion: opts.QakitVersion,
		Prev:         &prev,

		OverlayApprover: opts.OverlayApprover,
		OverlayCommit:   pinned,
	})
	if err != nil {
		return AddResult{}, err
	}

	added := make([]string, 0, len(requested))
	for _, m := range out.Modules {
		if !existing[m] {
			added = append(added, m)
		}
	}
	sort.Strings(added)

	return AddResult{
		Dir:          opts.Dir,
		Preset:       prev.Preset,
		Modules:      out.Modules,
		AddedModules: added,
		Adapters:     out.Adapters,
		DryRun:       opts.DryRun,
		Conflicts:    out.Conflicts,
		Warnings:     out.Warnings,
		Files:        out.Files,
	}, nil
}
