package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// OverlayInitOptions configures scaffolding a new team overlay repository.
type OverlayInitOptions struct {
	Dir    string
	DryRun bool
	Force  bool
}

// OverlayInitResult summarizes the planned or created overlay skeleton files.
type OverlayInitResult struct {
	Dir    string       `json:"dir"`
	DryRun bool         `json:"dry_run"`
	Files  []FileResult `json:"files"`
}

var overlaySkeletonFiles = map[string]string{
	"README.md": `# Team QA Overlay for qakit

This repository is a team overlay for [qakit](https://github.com/marekbrtkwcz/qakit).
Attach it to any project repository:

` + "```bash" + `
qakit init --preset ai-overlay --overlay https://github.com/<org>/<repo>.git#main
` + "```" + `

## Layout
- ` + "`skills/<name>/SKILL.md`" + ` — team-wide QA skills (managed by ` + "`qakit sync`" + `).
- ` + "`agents/<name>.md`" + ` — custom team agent roles (translated for every adapter).
- ` + "`files/`" + ` — seeded once into target repos (` + "`managed: false`" + `, never overwritten).
- ` + "`managed/`" + ` — managed files kept in sync across repos (` + "`managed: true`" + `).
`,
	"skills/team-qa-standards/SKILL.md": `---
name: team-qa-standards
description: Team-wide QA conventions, release-readiness expectations, and shared test environment hygiene layered on top of qakit core skills.
---

# Team QA Standards (Overlay)

## Hard Rules
- Every PR touching public APIs must include at least one negative/boundary test case.
- Reference the ticket ID in ` + "`qakit-waiver`" + ` reasons (e.g. ` + "`reason=\"JIRA-123 flaky upstream\"`" + `).
- Never point local tests at shared staging/production databases without explicit authorization.
`,
	"agents/team-qa-reviewer.md": `---
name: team-qa-reviewer
description: Read-only team QA reviewer enforcing organization-specific standards and release-readiness checks with an Approval Gate.
disallowedTools: Edit, Write
---

# Role: Team QA Reviewer

## Objective
Review test changes against ` + "`AGENTS.md`" + `, ` + "`qa-quality-gates`" + `, and ` + "`team-qa-standards`" + ` before merge.

## Rules
- Report findings grouped by severity (` + "`Blocker | Major | Minor`" + `) with concrete fixes.
- **Approval Gate:** Never edit files until the user explicitly approves.
`,
	"files/docs/team-qa-checklist.md": `# Team QA Release Checklist

- [ ] ` + "`qakit check --plain`" + ` passes cleanly.
- [ ] No new unwaived skips or weakened coverage thresholds.
- [ ] Target-environment acceptance recorded explicitly.
`,
	"managed/docs/team-qa-policy.md": `# Team QA Policy (Managed by Overlay)

This file is managed by the team qakit overlay. Update it in the overlay
repository and run ` + "`qakit overlay update`" + ` in consuming repositories.
`,
	".github/workflows/validate-overlay.yml": `name: Validate qakit overlay

on:
  pull_request:
  push:
    branches: [main]

permissions:
  contents: read

jobs:
  validate:
    runs-on: ubuntu-latest
    timeout-minutes: 10
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: stable
      - name: Install qakit
        run: go install github.com/marekbrtkwcz/qakit/cmd/qakit@latest
      - name: Smoke-test overlay against ai-overlay
        run: |
          TMP="$(mktemp -d)"
          qakit init --preset ai-overlay --adapters all --overlay . --dir "$TMP" --plain
          qakit status --dir "$TMP" --plain
          qakit audit --dir "$TMP" --plain
`,
}

// OverlayInit creates a starter team overlay repository layout (skills/,
// agents/, files/, managed/, README.md, and a CI validation workflow) in
// opts.Dir. Existing files are preserved unless opts.Force is true.
func OverlayInit(opts OverlayInitOptions) (OverlayInitResult, error) {
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		return OverlayInitResult{}, fmt.Errorf("overlay init requires a target directory")
	}
	defer lockDir(dir)()

	paths := make([]string, 0, len(overlaySkeletonFiles))
	for rel := range overlaySkeletonFiles {
		paths = append(paths, rel)
	}
	sort.Strings(paths)

	results := make([]FileResult, 0, len(paths))
	for _, rel := range paths {
		fullPath, err := safeJoin(dir, rel)
		if err != nil {
			return OverlayInitResult{}, err
		}
		_, statErr := os.Stat(fullPath)
		exists := statErr == nil
		if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return OverlayInitResult{}, fmt.Errorf("stat %s: %w", rel, statErr)
		}

		action := ActionCreate
		if exists {
			if !opts.Force {
				results = append(results, FileResult{Path: rel, Action: ActionSkipUnmanaged, Managed: false})
				continue
			}
			action = ActionUpdate
		}

		if !opts.DryRun {
			if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
				return OverlayInitResult{}, fmt.Errorf("mkdir %s: %w", filepath.Dir(rel), err)
			}
			if err := manifest.WriteFileAtomic(fullPath, []byte(overlaySkeletonFiles[rel]), 0o644); err != nil {
				return OverlayInitResult{}, fmt.Errorf("write %s: %w", rel, err)
			}
		}
		results = append(results, FileResult{Path: rel, Action: action, Managed: false})
	}

	return OverlayInitResult{
		Dir:    dir,
		DryRun: opts.DryRun,
		Files:  results,
	}, nil
}
