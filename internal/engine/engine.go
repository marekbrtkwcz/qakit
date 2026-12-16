package engine

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// Action describes what an engine operation will do (or did) for a single target path.
type Action string

const (
	ActionCreate        Action = "create"
	ActionOverwrite     Action = "overwrite"
	ActionUnchanged     Action = "unchanged"
	ActionSkipExists    Action = "skip-exists"
	ActionSkipUnmanaged Action = "skip-unmanaged"
	ActionUpdate        Action = "update"
	ActionConflictSkip  Action = "conflict-skip"
	ActionRemove        Action = "remove"
	ActionUntrack       Action = "untrack"
)

// FileResult records the planned or executed action for one file.
type FileResult struct {
	Path    string `json:"path"`
	Action  Action `json:"action"`
	Managed bool   `json:"managed"`
}

// InitOptions configures the init workflow.
type InitOptions struct {
	Dir      string
	Preset   string
	Overlay  string
	Adapters []string
	// Modules to attach. nil inherits modules from an existing .qakit.json;
	// a non-nil (possibly empty) slice replaces them explicitly.
	Modules      []string
	DryRun       bool
	Force        bool
	GoModule     string
	QakitVersion string
	// DetectPreset lets init propose the preset from the repository's own files
	// (playwright.config, go.mod, package.json) when Preset is empty and no
	// .qakit.json exists yet.
	DetectPreset bool
	// OverlayApprover approves fetching the overlay source. An explicitly
	// requested Overlay is user consent already; an inherited one is not.
	OverlayApprover OverlayApprover
	// OverlayRequireSigned enforces `git verify-commit` on remote overlay
	// commits immediately (even before .qakit.json exists) and persists
	// overlayRequireSigned: true in .qakit.json.
	OverlayRequireSigned bool
	// GitInit creates a Git repository with one initial commit of the files
	// init wrote, unless the target already lives in a work tree (a nested
	// repository is never created) or git is unavailable. Off by default so
	// engine callers that must not touch history (MCP, tests) stay explicit.
	GitInit bool
}

// InitResult summarizes what init planned or applied.
type InitResult struct {
	Dir       string       `json:"dir"`
	Preset    string       `json:"preset"`
	Overlay   string       `json:"overlay,omitempty"`
	Modules   []string     `json:"modules,omitempty"`
	Adapters  []string     `json:"adapters"`
	DryRun    bool         `json:"dry_run"`
	Conflicts int          `json:"conflicts"`
	Warnings  []string     `json:"warnings,omitempty"`
	Files     []FileResult `json:"files"`
	// Detected is true when stack detection found a preset suggestion. The
	// suggestion is reported but NOT installed: Preset stays the inherited or
	// default one unless --preset named the detected preset explicitly.
	Detected  bool            `json:"detected,omitempty"`
	Detection *StackDetection `json:"detection,omitempty"`
	// SuggestedModules lists attachable modules the repository markers imply
	// (e.g. openapi.yaml -> contract-openapi). Advisory only: never attached
	// implicitly; attach with --modules or `qakit add <module>`.
	SuggestedModules []ModuleSuggestion `json:"suggestedModules,omitempty"`
	// Git reports the Git step: nil when GitInit was not requested.
	Git *GitInitResult `json:"git,omitempty"`
}

// Init renders the selected preset, modules, and adapters, writes files (unless DryRun),
// and records SHA-256 digests in .qakit.json. Re-running init on an initialized repository
// preserves attached modules, inherits preset and adapters from the existing .qakit.json
// when they are not explicitly requested, and cleans up files orphaned by adapter/preset changes.
func Init(opts InitOptions) (InitResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	defer lockDir(opts.Dir)()

	prev, err := loadOptionalManifest(opts.Dir)
	if err != nil {
		return InitResult{}, err
	}

	// The downgrade guard runs inside reconcile, which every command shares.

	// Unspecified preset/adapters inherit from an existing manifest so re-init
	// never silently switches a repository to a different preset or adapter set.
	// On a fresh repository stack detection only SUGGESTS a preset (reported via
	// Detection): it is never installed implicitly, because a detected preset's
	// starter files (e.g. internal/api/handler.go for a bare go.mod, or
	// src/pricing.ts for vitest) can break `qakit verify` in a repository that
	// did not ask for them. Installing a detected preset requires --preset.
	preset := opts.Preset
	var detection *StackDetection
	if preset == "" {
		switch {
		case prev != nil && prev.Preset != "":
			preset = prev.Preset
		case opts.DetectPreset:
			det := DetectStack(opts.Dir)
			detection = &det
			preset = "ai-overlay"
		default:
			preset = "ai-overlay"
		}
	}
	adapters := opts.Adapters
	if len(adapters) == 0 {
		if prev != nil && len(prev.Adapters) > 0 {
			adapters = prev.Adapters
		} else {
			adapters = []string{"all"}
		}
	}

	modules := opts.Modules
	if modules == nil && prev != nil {
		modules = prev.Modules
	}

	overlay := strings.TrimSpace(opts.Overlay)
	if strings.EqualFold(overlay, "none") {
		overlay = ""
	} else if overlay == "" && prev != nil {
		overlay = strings.TrimSpace(prev.Overlay)
	}

	var pinned string
	if overlay != "" && prev != nil && overlay == strings.TrimSpace(prev.Overlay) {
		var perr error
		pinned, perr = pinnedOverlayCommit(opts.Dir, prev)
		if perr != nil {
			return InitResult{}, perr
		}
	}

	out, err := reconcile(reconcileInput{
		Dir:          opts.Dir,
		Preset:       preset,
		Overlay:      overlay,
		Modules:      modules,
		Adapters:     adapters,
		DryRun:       opts.DryRun,
		Force:        opts.Force,
		GoModule:     opts.GoModule,
		QakitVersion: opts.QakitVersion,
		Prev:         prev,

		OverlayApprover:      opts.OverlayApprover,
		OverlayCommit:        pinned,
		OverlayRequireSigned: opts.OverlayRequireSigned,
	})
	if err != nil {
		return InitResult{}, err
	}

	// Git comes last: the files must be on disk, and the initial commit must
	// hold exactly what this run wrote. The manifest is not part of Files, so
	// it is added explicitly — an untracked .qakit.json would be invisible to
	// `git diff` and to --recursive workspace selection. Warnings never fail
	// the init.
	var gitRes *GitInitResult
	warnings := out.Warnings
	if opts.GitInit {
		var gitWarnings []string
		if out.Conflicts > 0 {
			// Conflicts mean the CLI will exit with code 3; creating the
			// repository and a partial commit now would leave the workspace
			// in a half-initialized state.
			gitRes = &GitInitResult{Skipped: fmt.Sprintf("skipped: init reported %d conflict(s); re-run with --force before the Git repository is created", out.Conflicts)}
		} else {
			gitRes, gitWarnings = initGitRepo(opts.Dir, createdPaths(out.Files), out.Modules, opts.DryRun)
		}
		warnings = append(warnings, gitWarnings...)
	}

	res := InitResult{
		Dir:       opts.Dir,
		Preset:    preset,
		Overlay:   overlay,
		Modules:   out.Modules,
		Adapters:  out.Adapters,
		DryRun:    opts.DryRun,
		Conflicts: out.Conflicts,
		Warnings:  warnings,
		Files:     out.Files,
		Detected:  detection != nil && detection.Preset != "",
		Detection: detection,
		Git:       gitRes,
	}
	if opts.DetectPreset {
		res.SuggestedModules = SuggestModules(opts.Dir, preset)
	}
	return res, nil
}

// loadOptionalManifest returns nil (without error) when .qakit.json does not exist yet.
func loadOptionalManifest(dir string) (*manifest.Manifest, error) {
	m, err := manifest.Load(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("load %s: %w", manifest.FileName, err)
	}
	return &m, nil
}
