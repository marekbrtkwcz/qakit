package manifest

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// maxExtendsDepth bounds the `extends` chain: every link must point at a
// strict ancestor directory, so a cycle is impossible, and the cap keeps a
// malformed manifest from walking up forever. A chain longer than the cap is
// an error, never a silent truncation that would drop the farthest
// ancestors' gates and excludes.
const maxExtendsDepth = 16

// Inheritance reports the effective monorepo configuration of a workspace
// that opted into `"extends"`: where its verify gates and audit excludes
// come from, after the merge. It is the provenance report `qakit status
// --json` exposes, so a JSON consumer can always tell an inherited value
// from one the workspace defined itself.
type Inheritance struct {
	// Extends is the raw "extends" value from the workspace manifest.
	Extends string `json:"extends"`
	// Chain lists the manifest directories from the workspace (first) up to
	// the last ancestor that still declares "extends".
	Chain []string `json:"chain"`
	// VerifyFrom is the directory whose verify block is effective (the
	// workspace itself, or the nearest ancestor with gates).
	VerifyFrom string `json:"verifyFrom"`
	// AuditFrom lists the directories whose audit.exclude entries are
	// merged, from the farthest ancestor down to the workspace.
	AuditFrom []string `json:"auditFrom"`
	// Verify is the effective verify block.
	Verify *VerifyConfig `json:"verify"`
	// AuditExclude is the effective, deduplicated exclude list.
	AuditExclude []string `json:"auditExclude"`
	// AuditDisable is the effective, deduplicated list of disabled audit rules.
	AuditDisable []string `json:"auditDisable,omitempty"`
}

// ResolveInheritance loads the manifest chain starting at dir and merges the
// inherited configuration:
//
//   - verify: the workspace's own gates win; an empty or absent verify block
//     inherits the nearest ancestor that defines gates;
//   - audit.exclude: the union of every chain member's excludes, the
//     workspace's own first, deduplicated. An ancestor's entry is anchored
//     at the ancestor's directory and rebased onto the workspace (see
//     rebaseExclude); an entry outside the workspace is dropped.
//
// Every "extends" link must resolve to a strict ancestor directory holding a
// .qakit.json; anything else is an error, never a silent skip.
func ResolveInheritance(dir string) (Inheritance, error) {
	if dir == "" {
		dir = "."
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Inheritance{}, fmt.Errorf("resolve %s: %w", dir, err)
	}

	m, err := Load(dir)
	if err != nil {
		return Inheritance{}, fmt.Errorf("load %s: %w", FileName, err)
	}
	res := Inheritance{Extends: strings.TrimSpace(m.Extends)}
	if res.Extends == "" {
		// No inheritance: the manifest is its own source of truth.
		res.Chain = []string{dir}
		res.VerifyFrom = dir
		res.Verify = m.Verify
		if m.Audit != nil {
			res.AuditFrom = []string{dir}
			res.AuditExclude = normalizeExcludes(m.Audit.Exclude)
			res.AuditDisable = normalizeDisabledRules(m.Audit.Disable)
		}
		return res, nil
	}

	// Walk the chain from the workspace upward. Every manifest on the chain
	// contributes its excludes; the first verify block (from the workspace
	// up) wins.
	chain := []string{dir}
	excludes := normalizeExcludes(auditExcludesOf(m))
	disabled := normalizeDisabledRules(auditDisablesOf(m))
	auditFrom := dirsIf(len(excludes) > 0 || len(disabled) > 0, dir)
	res.VerifyFrom = ""
	if m.Verify != nil && len(m.Verify.Gates) > 0 {
		res.VerifyFrom = dir
		res.Verify = m.Verify
	}
	cur := dir
	curAbs := abs
	for depth := 0; ; depth++ {
		if depth == maxExtendsDepth {
			return Inheritance{}, fmt.Errorf("\"extends\" chain from %s is too deep: more than %d links", dir, maxExtendsDepth)
		}
		parent, perr := extendsTarget(cur, m.Extends)
		if perr != nil {
			return Inheritance{}, perr
		}
		parentAbs, aerr := filepath.Abs(parent)
		if aerr != nil {
			return Inheritance{}, fmt.Errorf("resolve extends %q: %w", m.Extends, aerr)
		}
		if !isStrictAncestor(parentAbs, curAbs) {
			return Inheritance{}, fmt.Errorf("invalid \"extends\" %q in %s: must point at a strict ancestor directory holding %s", m.Extends, cur, FileName)
		}
		pm, lerr := Load(parent)
		if lerr != nil {
			return Inheritance{}, fmt.Errorf("load %s from %s (extends %q): %w", FileName, parent, m.Extends, lerr)
		}
		chain = append(chain, parent)
		wsRel, rerr := filepath.Rel(parentAbs, abs)
		if rerr != nil {
			return Inheritance{}, fmt.Errorf("relate %s to %s: %w", dir, parent, rerr)
		}
		for _, ex := range normalizeExcludes(auditExcludesOf(pm)) {
			ex, ok := rebaseExclude(ex, filepath.ToSlash(wsRel))
			if ok && !excludeSeen(excludes, ex) {
				excludes = append(excludes, ex)
				auditFrom = append(auditFrom, parent)
			}
		}
		for _, dr := range normalizeDisabledRules(auditDisablesOf(pm)) {
			if !excludeSeen(disabled, dr) {
				disabled = append(disabled, dr)
			}
		}
		if res.VerifyFrom == "" && pm.Verify != nil && len(pm.Verify.Gates) > 0 {
			res.VerifyFrom = parent
			res.Verify = pm.Verify
		}
		next := strings.TrimSpace(pm.Extends)
		if next == "" {
			break
		}
		cur, curAbs, m = parent, parentAbs, pm
	}

	res.Chain = chain
	res.AuditExclude = excludes
	res.AuditDisable = disabled
	res.AuditFrom = auditFrom
	return res, nil
}

func auditDisablesOf(m Manifest) []string {
	if m.Audit == nil {
		return nil
	}
	return m.Audit.Disable
}

func normalizeDisabledRules(raw []string) []string {
	var out []string
	for _, r := range raw {
		norm := strings.ToLower(strings.TrimSpace(r))
		if norm == "" || excludeSeen(out, norm) {
			continue
		}
		out = append(out, norm)
	}
	return out
}

// extendsTarget resolves one extends link relative to dir.
func extendsTarget(dir, extends string) (string, error) {
	e := strings.TrimSpace(extends)
	if e == "" {
		return "", fmt.Errorf("empty \"extends\" in %s", dir)
	}
	if cleaned := filepath.ToSlash(filepath.Clean(e)); cleaned == "." || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("invalid \"extends\" %q in %s: must be a relative path to an ancestor directory", e, dir)
	}
	return filepath.Join(dir, filepath.FromSlash(e)), nil
}

// isStrictAncestor reports whether parent is a proper prefix of child on
// cleaned absolute paths, so ".." from a workspace to its root is fine while
// sideways or escaping links are rejected.
func isStrictAncestor(parent, child string) bool {
	p := filepath.Clean(parent)
	c := filepath.Clean(child)
	if p == c {
		return false
	}
	// A filesystem root ("/" or `C:\`) already ends with the separator.
	prefix := p
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	return strings.HasPrefix(c, prefix)
}

// rebaseExclude translates an ancestor's normalized audit.exclude entry onto
// a workspace at wsRel (slash path of the workspace relative to the
// ancestor). The audit matches entries against workspace-relative paths, so:
//
//   - a single-segment entry ("node_modules", "*.gen.go") is a name match
//     that applies at any depth and is kept as is;
//   - a multi-segment entry is anchored at the ancestor: its leading
//     segments are matched against the workspace path. Entries pointing
//     inside the workspace lose that prefix ("api/gen" -> "gen"), entries
//     covering the whole workspace become "*", and entries elsewhere in the
//     monorepo are dropped (ok=false).
func rebaseExclude(entry, wsRel string) (string, bool) {
	if !strings.Contains(entry, "/") {
		return entry, true
	}
	es := strings.Split(entry, "/")
	ws := strings.Split(wsRel, "/")
	for i, seg := range ws {
		if i == len(es) {
			// The entry names an ancestor of the workspace: all of it is excluded.
			return "*", true
		}
		if !segmentMatches(es[i], seg) {
			return "", false
		}
	}
	if len(es) == len(ws) {
		return "*", true
	}
	return strings.Join(es[len(ws):], "/"), true
}

// segmentMatches reports whether one exclude segment (literal or glob)
// matches one path segment; a malformed glob compares literally.
func segmentMatches(pattern, seg string) bool {
	if ok, err := path.Match(pattern, seg); err == nil {
		return ok
	}
	return pattern == seg
}

func auditExcludesOf(m Manifest) []string {
	if m.Audit == nil {
		return nil
	}
	return m.Audit.Exclude
}

// normalizeExcludes mirrors the audit engine's normalization: slash paths,
// trimmed, no empty entries.
func normalizeExcludes(in []string) []string {
	out := make([]string, 0, len(in))
	for _, ex := range in {
		ex = strings.Trim(filepath.ToSlash(strings.TrimSpace(ex)), "/")
		if ex != "" {
			out = append(out, ex)
		}
	}
	return out
}

func dirsIf(cond bool, dir string) []string {
	if !cond {
		return nil
	}
	return []string{dir}
}

func excludeSeen(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
