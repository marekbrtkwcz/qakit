package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// RepoWarnings inspects repository-level configuration for common pitfalls that
// do not prevent binary lookups from succeeding (e.g. git-hooks attached while
// git core.hooksPath is not pointed at .githooks). It never modifies the repo.
func RepoWarnings(dir string, m *manifest.Manifest) []string {
	if m == nil {
		return nil
	}
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	var warnings []string
	if hasManifestModule(m.Modules, "git-hooks") {
		ctx, cancel := context.WithTimeout(context.Background(), defaultProbeTimeout)
		defer cancel()

		// Only warn when dir is actually inside a Git work tree.
		inTree, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--is-inside-work-tree").Output()
		if err == nil && strings.TrimSpace(string(inTree)) == "true" {
			rawOut, _ := exec.CommandContext(ctx, "git", "-C", dir, "config", "--get", "core.hooksPath").Output()
			raw := strings.TrimSpace(string(rawOut))
			norm := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(raw), "./"), "/")
			if norm != ".githooks" {
				if raw == "" {
					warnings = append(warnings, "git-hooks module is attached, but git core.hooksPath is not set to .githooks (hooks are inactive); run 'git config core.hooksPath .githooks' or 'qakit doctor --fix'")
				} else {
					warnings = append(warnings, fmt.Sprintf("git-hooks module is attached, but git core.hooksPath is %q instead of .githooks (qakit hooks are inactive); run 'git config core.hooksPath .githooks' or 'qakit doctor --fix'", raw))
				}
			}
		}
	}

	for _, relPath := range []string{"CLAUDE.md", "GEMINI.md", ".github/copilot-instructions.md"} {
		fullPath, exists, err := safeRegularFile(dir, relPath)
		if err != nil || !exists {
			continue
		}
		data, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}
		if !bytes.Contains(data, []byte("AGENTS.md")) {
			warnings = append(warnings, fmt.Sprintf("%s exists without referencing AGENTS.md; run 'qakit doctor --fix' to append the reference", relPath))
		}
	}

	return warnings
}

func hasManifestModule(modules []string, name string) bool {
	for _, mod := range modules {
		if strings.EqualFold(strings.TrimSpace(mod), name) {
			return true
		}
	}
	return false
}

// FixResult describes one automatic repair applied by FixRepoIssues.
type FixResult struct {
	Action  string `json:"action"`
	Detail  string `json:"detail"`
	Applied bool   `json:"applied"`
}

// FixRepoIssues repairs common repository configuration problems detected by
// RepoWarnings and overlay reference warnings. It only touches repository-local
// configuration (git config, CLAUDE.md/GEMINI.md/.github/copilot-instructions.md
// references); it never modifies system state. Returns the list of applied fixes.
func FixRepoIssues(dir string, m *manifest.Manifest) []FixResult {
	var fixes []FixResult
	if m == nil {
		return fixes
	}
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}

	// Fix 1: git-hooks module attached but core.hooksPath not pointing at .githooks.
	if hasManifestModule(m.Modules, "git-hooks") {
		ctx, cancel := context.WithTimeout(context.Background(), defaultProbeTimeout)
		defer cancel()
		inTree, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--is-inside-work-tree").Output()
		if err == nil && strings.TrimSpace(string(inTree)) == "true" {
			rawOut, _ := exec.CommandContext(ctx, "git", "-C", dir, "config", "--get", "core.hooksPath").Output()
			raw := strings.TrimSpace(string(rawOut))
			norm := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(raw), "./"), "/")
			if norm != ".githooks" {
				cmd := exec.CommandContext(ctx, "git", "-C", dir, "config", "core.hooksPath", ".githooks")
				if out, err := cmd.CombinedOutput(); err != nil {
					detail := strings.TrimSpace(string(out))
					if detail == "" {
						detail = err.Error()
					}
					fixes = append(fixes, FixResult{
						Action:  "git-hooks",
						Detail:  fmt.Sprintf("failed to set core.hooksPath: %s", detail),
						Applied: false,
					})
				} else {
					fixes = append(fixes, FixResult{
						Action:  "git-hooks",
						Detail:  "set git core.hooksPath=.githooks (qakit git hooks are now active)",
						Applied: true,
					})
				}
			}
		}
	}

	// Fix 2–4: CLAUDE.md, GEMINI.md, and .github/copilot-instructions.md
	// existing without referencing AGENTS.md. Never follow symlinks so a
	// cloned repository cannot redirect writes outside dir.
	overlayFixes := []struct {
		action  string
		relPath string
		line    string
	}{
		{action: "claude-md", relPath: "CLAUDE.md", line: "@AGENTS.md"},
		{action: "gemini-md", relPath: "GEMINI.md", line: "@./AGENTS.md"},
		{action: "copilot-instructions", relPath: ".github/copilot-instructions.md", line: "See [AGENTS.md](../AGENTS.md) for project rules."},
	}
	for _, of := range overlayFixes {
		if fix, ok := fixOverlayReference(dir, of.action, of.relPath, of.line); ok {
			fixes = append(fixes, fix)
		}
	}

	return fixes
}

// fixOverlayReference appends refLine to relPath inside dir when relPath is a
// regular file that does not already reference AGENTS.md. Symbolic links at
// any component below dir are refused so fixes never escape the repository.
func fixOverlayReference(dir, action, relPath, refLine string) (FixResult, bool) {
	fullPath, exists, err := safeRegularFile(dir, relPath)
	if err != nil {
		return FixResult{
			Action:  action,
			Detail:  fmt.Sprintf("refused to update %s: %v", relPath, err),
			Applied: false,
		}, true
	}
	if !exists {
		return FixResult{}, false
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return FixResult{
			Action:  action,
			Detail:  fmt.Sprintf("failed to read %s: %v", relPath, err),
			Applied: false,
		}, true
	}
	if bytes.Contains(data, []byte("AGENTS.md")) {
		return FixResult{}, false
	}
	var buf bytes.Buffer
	buf.Write(data)
	if len(data) > 0 && data[len(data)-1] != '\n' {
		buf.WriteByte('\n')
	}
	buf.WriteString(refLine)
	buf.WriteByte('\n')
	if err := manifest.WriteFileAtomic(fullPath, buf.Bytes(), 0o644); err != nil {
		return FixResult{
			Action:  action,
			Detail:  fmt.Sprintf("failed to update %s: %v", relPath, err),
			Applied: false,
		}, true
	}
	return FixResult{
		Action:  action,
		Detail:  fmt.Sprintf("added '%s' reference to %s", refLine, relPath),
		Applied: true,
	}, true
}

// safeRegularFile resolves relPath inside dir, rejecting symlinks at every
// component below dir. Returns (fullPath, true, nil) only for an existing
// regular file.
func safeRegularFile(dir, relPath string) (string, bool, error) {
	native := filepath.FromSlash(relPath)
	if !filepath.IsLocal(native) {
		return "", false, fmt.Errorf("unsafe path %q", relPath)
	}
	cur := dir
	parts := strings.Split(native, string(filepath.Separator))
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			rel, _ := filepath.Rel(dir, cur)
			return "", false, fmt.Errorf("symbolic link %q could point outside the repository", filepath.ToSlash(rel))
		}
		if i == len(parts)-1 && !info.Mode().IsRegular() {
			return "", false, nil
		}
	}
	return cur, true, nil
}
