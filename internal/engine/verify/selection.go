package verify

import (
	"errors"
	"fmt"
	"os/exec"
	"path"
	"sort"
	"strings"
)

// applyShard keeps the gates of one shard: shard i of n runs the gates at
// positions (index mod n) == i-1 in the resolved list, so the union of the
// n shards is the full list with every gate on exactly one shard. The
// deterministic positional split keeps a shard's content stable while the
// gate list grows.
func applyShard(gates []GateCommand, index, count int) (kept []GateCommand, skipped []string, err error) {
	if count < 2 {
		return nil, nil, fmt.Errorf("shard count must be at least 2, got %d (a single shard runs everything; split the list instead)", count)
	}
	if index < 1 || index > count {
		return nil, nil, fmt.Errorf("shard index must be between 1 and %d, got %d", count, index)
	}
	for pos, g := range gates {
		if pos%count == index-1 {
			kept = append(kept, g)
		} else {
			skipped = append(skipped, g.Name)
		}
	}
	return kept, skipped, nil
}

// applyChanged keeps the gates touched by a change: a gate without paths
// always runs (unscoped), a gate with paths runs only when at least one
// changed file matches one of its globs. Directly matched gates are ordered
// ahead of unscoped catch-all gates so --fail-fast surfaces regressions in
// changed code immediately.
func applyChanged(gates []GateCommand, changed []string) (kept []GateCommand, skipped []string) {
	var matchedGates []GateCommand
	var unscopedGates []GateCommand
	for _, g := range gates {
		if len(g.Paths) == 0 {
			unscopedGates = append(unscopedGates, g)
			continue
		}
		matched := false
		for _, pattern := range g.Paths {
			for _, file := range changed {
				if gatePathMatches(pattern, file) {
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if matched {
			matchedGates = append(matchedGates, g)
		} else {
			skipped = append(skipped, g.Name)
		}
	}
	kept = make([]GateCommand, 0, len(matchedGates)+len(unscopedGates))
	kept = append(kept, matchedGates...)
	kept = append(kept, unscopedGates...)
	return kept, skipped
}

// normalizeTags trims, drops empties, and lowercases requested tags so
// --tags SMOKE and a gate tag "smoke" match.
func normalizeTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		if n := strings.ToLower(strings.TrimSpace(t)); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// applyTags keeps the gates selected by --tags: an untagged gate always runs
// (lint, typecheck — infrastructure, not a test suite), a tagged gate runs
// only when its tags intersect the requested set. A requested tag that matches
// no gate at all is an error listing the available tags: a typo must never
// silently run only the untagged gates and read as a green suite.
func applyTags(gates []GateCommand, tags []string) (kept []GateCommand, skipped []string, err error) {
	wanted := normalizeTags(tags)
	if len(wanted) == 0 {
		return gates, nil, nil
	}
	gateTags := make(map[string]bool, len(gates)) // all tags any gate declares
	hit := make(map[string]bool, len(wanted))     // requested tags that matched at least one gate
	for _, g := range gates {
		for _, t := range g.Tags {
			gateTags[strings.ToLower(strings.TrimSpace(t))] = true
		}
	}
	for _, w := range wanted {
		if !gateTags[w] {
			if len(gateTags) == 0 {
				return nil, nil, fmt.Errorf("no gates are tagged in this repository, so --tags %q cannot match anything (tag a verify.gates entry with \"tags\")", w)
			}
			avail := make([]string, 0, len(gateTags))
			for t := range gateTags {
				avail = append(avail, t)
			}
			sort.Strings(avail)
			return nil, nil, fmt.Errorf("unknown tag %q (available: %s)", w, strings.Join(avail, ", "))
		}
		hit[w] = true
	}
	for _, g := range gates {
		if len(g.Tags) == 0 {
			kept = append(kept, g)
			continue
		}
		match := false
		for _, t := range g.Tags {
			if hit[strings.ToLower(strings.TrimSpace(t))] {
				match = true
				break
			}
		}
		if match {
			kept = append(kept, g)
		} else {
			skipped = append(skipped, g.Name)
		}
	}
	return kept, skipped, nil
}

// gatePathMatches reports whether a changed file (slash-separated, relative
// to the repository) falls under a gate paths pattern. A pattern ending in
// "/" matches everything below that directory; anything else is a
// path.Match glob matched against the file path.
func gatePathMatches(pattern, file string) bool {
	if strings.HasSuffix(pattern, "/") {
		return strings.HasPrefix(file, pattern)
	}
	matched, err := path.Match(pattern, file)
	return err == nil && matched
}

// changedFiles lists the files changed relative to a git revision (slash-
// separated, relative to the repository root), including committed and
// uncommitted modifications but not untracked files: `git diff` compares the
// revision with the working tree, which is exactly the scope `--changed`
// promises. A missing git or an unknown revision is an error, never a silent
// "nothing changed".
func changedFiles(dir, base string) ([]string, error) {
	base = strings.TrimSpace(base)
	if base == "" {
		return nil, fmt.Errorf("changed base revision must not be empty")
	}
	cmd := exec.Command("git", "-C", dir, "diff", "--name-only", "--diff-filter=ACMR", base)
	out, err := cmd.Output()
	if err != nil {
		var execErr *exec.ExitError
		if errors.As(err, &execErr) {
			if stderr := strings.TrimSpace(string(execErr.Stderr)); stderr != "" {
				return nil, fmt.Errorf("git diff against %s failed: %s", base, stderr)
			}
		}
		return nil, fmt.Errorf("git diff against %s failed: %w", base, err)
	}
	var files []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			files = append(files, strings.ReplaceAll(name, `\`, "/"))
		}
	}
	return files, nil
}

// ChangedFiles is changedFiles exported for the recursive runner, which
// resolves the monorepo change set once at the root.
func ChangedFiles(dir, base string) ([]string, error) {
	return changedFiles(dir, base)
}

// ChangedFilesIn lists the changed files relative to dir itself: git reports
// repository-root-relative paths while gate "paths" globs are written
// relative to the workspace, and a recursive run needs root-relative paths
// to decide whether a workspace is touched at all. Files outside dir are
// dropped — a gate glob cannot escape the workspace, so they can never
// match anything.
func ChangedFilesIn(dir, base string) ([]string, error) {
	prefix, err := gitShowPrefix(dir)
	if err != nil {
		return nil, err
	}
	all, err := changedFiles(dir, base)
	if err != nil {
		return nil, err
	}
	if prefix == "" {
		return all, nil
	}
	out := make([]string, 0, len(all))
	for _, f := range all {
		if strings.HasPrefix(f, prefix) {
			out = append(out, strings.TrimPrefix(f, prefix))
		}
	}
	return out, nil
}

// gitShowPrefix returns dir's path relative to its Git repository root
// ("" at the root itself), with forward slashes and a trailing slash.
func gitShowPrefix(dir string) (string, error) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-prefix").Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse in %s failed: %w", dir, err)
	}
	return strings.TrimSpace(strings.ReplaceAll(string(out), `\`, "/")), nil
}
