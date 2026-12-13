package engine

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// maxWorkspaceAutoDepth bounds the recursive .qakit.json discovery when the
// root manifest declares no explicit workspaces globs: deep enough for
// services/*/ and packages/*/ layouts, shallow enough to stay cheap and to
// never descend into vendor trees.
const maxWorkspaceAutoDepth = 3

// skipWorkspaceDirs are directory names never descended into during
// auto-discovery (VCS internals, dependency caches, build output).
var skipWorkspaceDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true,
	"dist": true, "build": true, "target": true, ".venv": true, "__pycache__": true,
}

// ResolveWorkspaces returns the sorted list of workspace directories under
// root that contain their own .qakit.json. The root itself is always first when
// it has a manifest.
//
// When patterns is non-empty, each entry is a glob relative to root (e.g.
// "services/*"); matches must be directories containing .qakit.json.
// When patterns is empty, workspaces are auto-discovered by walking root up to
// maxWorkspaceAutoDepth levels, skipping VCS/dependency directories and
// symlinks, and collecting directories that contain .qakit.json.
//
// Every returned path is guaranteed to stay inside root: patterns are validated
// by manifest.ValidateWorkspaces, glob matches are checked with
// filepath.IsLocal, and no path component below root may be a symlink.
func ResolveWorkspaces(root string, patterns []string) ([]string, error) {
	if err := manifest.ValidateWorkspaces(patterns); err != nil {
		return nil, err
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if resolved, rerr := filepath.EvalSymlinks(absRoot); rerr == nil {
		absRoot = resolved
	}

	seen := map[string]bool{}
	var out []string
	add := func(dir string) {
		if seen[dir] {
			return
		}
		seen[dir] = true
		out = append(out, dir)
	}

	// The root itself is a workspace when it carries a manifest.
	if hasManifest(absRoot) {
		add(absRoot)
	}

	if len(patterns) > 0 {
		for _, pattern := range patterns {
			matches, err := filepath.Glob(filepath.Join(absRoot, filepath.FromSlash(strings.TrimSpace(pattern))))
			if err != nil {
				return nil, fmt.Errorf("invalid workspaces glob %q: %w", pattern, err)
			}
			for _, m := range matches {
				rel, err := filepath.Rel(absRoot, m)
				if err != nil || !filepath.IsLocal(rel) {
					return nil, fmt.Errorf("workspaces glob %q resolved outside the repository root: %s", pattern, m)
				}
				info, ok := lstatNoSymlinks(absRoot, rel)
				if !ok {
					continue // dangling match, or a symlink on the way: never follow it
				}
				if !info.IsDir() || !hasManifest(m) {
					continue
				}
				add(m)
			}
		}
	} else {
		err := filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // unreadable subtree: skip, never fail the whole run
			}
			if d.IsDir() {
				if path != absRoot {
					depth := strings.Count(strings.TrimPrefix(path, absRoot), string(filepath.Separator))
					if depth >= maxWorkspaceAutoDepth {
						return fs.SkipDir
					}
					if skipWorkspaceDirs[d.Name()] || strings.HasPrefix(d.Name(), ".") && d.Name() != "." {
						return fs.SkipDir
					}
					if info, serr := os.Lstat(path); serr == nil && info.Mode()&os.ModeSymlink != 0 {
						return fs.SkipDir
					}
				}
				return nil
			}
			if d.Name() == manifest.FileName {
				wsDir := filepath.Dir(path)
				if wsDir != absRoot {
					add(wsDir)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	sort.Strings(out)
	// Keep the root first even after sorting.
	if hasManifest(absRoot) {
		for i, d := range out {
			if d == absRoot && i != 0 {
				out = append([]string{absRoot}, append(out[:i], out[i+1:]...)...)
				break
			}
		}
	}
	return out, nil
}

// lstatNoSymlinks walks rel (a local path below absRoot) one component at a
// time and returns the Lstat of the last one. ok is false when any component
// is missing or is a symbolic link. filepath.Glob follows symlinks on
// intermediate directories ("link/*" lists the link target's children), so
// checking only the final component would let a workspace escape the root.
func lstatNoSymlinks(absRoot, rel string) (info os.FileInfo, ok bool) {
	cur := absRoot
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil || fi.Mode()&os.ModeSymlink != 0 {
			return nil, false
		}
		info = fi
	}
	return info, info != nil
}

func hasManifest(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, manifest.FileName))
	return err == nil && !info.IsDir()
}

// ResolveWorkspaceCandidates returns sorted directories matching the root
// manifest's workspaces globs, whether or not they already contain .qakit.json.
// Unlike ResolveWorkspaces it is meant for `init --recursive`, which must see
// not-yet-initialized directories too. The same safety rules apply: patterns
// are validated, matches must stay inside root, symlinks are never followed.
// It requires non-empty patterns: auto-discovery is intentionally not offered
// for init, which must never initialize arbitrary subdirectories by accident.
func ResolveWorkspaceCandidates(root string, patterns []string) ([]string, error) {
	if len(patterns) == 0 {
		return nil, fmt.Errorf("no \"workspaces\" globs in root %s: init --recursive requires explicit workspaces patterns", manifest.FileName)
	}
	if err := manifest.ValidateWorkspaces(patterns); err != nil {
		return nil, err
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if resolved, rerr := filepath.EvalSymlinks(absRoot); rerr == nil {
		absRoot = resolved
	}

	seen := map[string]bool{}
	var out []string
	for _, pattern := range patterns {
		matches, err := filepath.Glob(filepath.Join(absRoot, filepath.FromSlash(strings.TrimSpace(pattern))))
		if err != nil {
			return nil, fmt.Errorf("invalid workspaces glob %q: %w", pattern, err)
		}
		for _, m := range matches {
			rel, err := filepath.Rel(absRoot, m)
			if err != nil || !filepath.IsLocal(rel) {
				return nil, fmt.Errorf("workspaces glob %q resolved outside the repository root: %s", pattern, m)
			}
			info, ok := lstatNoSymlinks(absRoot, rel)
			if !ok || !info.IsDir() {
				continue
			}
			if seen[m] {
				continue
			}
			seen[m] = true
			out = append(out, m)
		}
	}
	sort.Strings(out)
	return out, nil
}
