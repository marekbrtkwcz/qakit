package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	FileName      = ".qakit.json"
	SchemaVersion = 2
)

// FileEntry tracks a file generated or seeded by qakit.
type FileEntry struct {
	SHA256  string `json:"sha256"`
	Managed bool   `json:"managed"`
}

// VerifyGate defines a custom verification command configured in .qakit.json.
type VerifyGate struct {
	Name    string   `json:"name"`
	Command []string `json:"command"`
	// Env holds extra KEY=VALUE entries for the child process. Each entry must
	// be a valid KEY=VALUE pair with a non-empty key.
	Env []string `json:"env,omitempty"`
	// Paths declares slash-separated relative globs (or a directory when the
	// pattern ends with "/") that scope the gate for `qakit verify --changed`:
	// the gate runs when any file changed relative to the given git revision
	// matches. An empty list always runs (the gate is unscoped).
	Paths []string `json:"paths,omitempty"`
	// Tags labels the gate for `qakit verify --tags`: a tagged gate runs only
	// when the requested tags intersect its own (compared case-insensitively);
	// an untagged gate always runs. Tag a test-runner gate per suite, e.g.
	// {"name": "tests-smoke", "command": ["npx", "playwright", "test", "--grep", "@smoke"], "tags": ["smoke"]}.
	Tags []string `json:"tags,omitempty"`
}

// Validate checks that the gate's name, command, env entries, and path globs
// are well-formed.
func (g VerifyGate) Validate() error {
	if strings.TrimSpace(g.Name) == "" {
		return fmt.Errorf("verify gate name must not be empty")
	}
	if len(g.Command) == 0 || strings.TrimSpace(g.Command[0]) == "" {
		return fmt.Errorf("verify gate %q has an empty command", g.Name)
	}
	for _, e := range g.Env {
		key, _, found := strings.Cut(e, "=")
		if !found || strings.TrimSpace(key) == "" {
			return fmt.Errorf("verify gate %q has invalid env entry %q (expected KEY=VALUE)", g.Name, e)
		}
	}
	for _, p := range g.Paths {
		if strings.TrimSpace(p) == "" {
			return fmt.Errorf("verify gate %q has an empty paths entry", g.Name)
		}
		if strings.Contains(p, `\`) {
			return fmt.Errorf("verify gate %q paths entry %q must use forward slashes", g.Name, p)
		}
		if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "../") || p == ".." {
			return fmt.Errorf("verify gate %q paths entry %q must stay inside the repository", g.Name, p)
		}
	}
	for _, t := range g.Tags {
		// Tags are matched comma-separated on the CLI (--tags a,b), so a tag
		// containing a comma or whitespace could never be requested exactly.
		if strings.TrimSpace(t) == "" {
			return fmt.Errorf("verify gate %q has an empty tags entry", g.Name)
		}
		if strings.ContainsAny(t, ", \t") {
			return fmt.Errorf("verify gate %q tags entry %q must be a single word without commas or whitespace", g.Name, t)
		}
	}
	return nil
}

// VerifyConfig holds repository-level verification gates in .qakit.json.
// When present with one or more gates, qakit verify runs these gates instead of
// (or in addition to missing) preset defaults — enabling verify on ai-overlay
// and custom tech stacks.
type VerifyConfig struct {
	Gates []VerifyGate `json:"gates,omitempty"`
}

// PyramidConfig holds optional thresholds for the `report --pyramid`
// inverted-pyramid warning. Percentages are shares of total test cases.
type PyramidConfig struct {
	// MinUnitPct warns when the unit layer's case share falls below this
	// percentage (0-100).
	MinUnitPct *float64 `json:"minUnitPct,omitempty"`
	// MaxE2ePct warns when the e2e layer's case share exceeds this
	// percentage (0-100).
	MaxE2ePct *float64 `json:"maxE2ePct,omitempty"`
}

// Validate checks that the configured percentages are within 0-100.
func (c PyramidConfig) Validate() error {
	for name, v := range map[string]*float64{"minUnitPct": c.MinUnitPct, "maxE2ePct": c.MaxE2ePct} {
		if v != nil && (*v < 0 || *v > 100) {
			return fmt.Errorf("report.pyramid.%s must be between 0 and 100, got %v", name, *v)
		}
	}
	return nil
}

// ReportConfig holds repository-level settings for `qakit report` in .qakit.json.
type ReportConfig struct {
	Pyramid *PyramidConfig `json:"pyramid,omitempty"`
}

// AuditConfig holds repository-level settings for `qakit audit` in .qakit.json.
// Excluded paths/globs are merged with CLI `--exclude` flags so local runs, CI,
// and MCP `qakit_audit` share one source of truth. Disable selectively turns off
// individual audit rules (except ratchet-regression) and is guarded by --ratchet.
type AuditConfig struct {
	Exclude []string `json:"exclude,omitempty"`
	Disable []string `json:"disable,omitempty"`
}

// Manifest is stored in .qakit.json at the target repository root.
type Manifest struct {
	SchemaVersion int    `json:"schemaVersion"`
	QakitVersion  string `json:"qakitVersion"`
	Preset        string `json:"preset"`
	Overlay       string `json:"overlay,omitempty"`
	// OverlayCommit pins the resolved commit SHA of a remote Git overlay so
	// later runs reuse the cached clone offline and detect upstream changes.
	OverlayCommit string `json:"overlay_commit,omitempty"`
	// OverlayRequireSigned makes every remote overlay commit pass
	// `git verify-commit` (GPG or SSH signature trusted by the local git
	// configuration) before its content is applied, also on a cache hit.
	OverlayRequireSigned bool                 `json:"overlayRequireSigned,omitempty"`
	Modules              []string             `json:"modules,omitempty"`
	Adapters             []string             `json:"adapters"`
	Verify               *VerifyConfig        `json:"verify,omitempty"`
	Audit                *AuditConfig         `json:"audit,omitempty"`
	// Report holds optional report settings (currently: pyramid thresholds).
	Report *ReportConfig `json:"report,omitempty"`
	Files                map[string]FileEntry `json:"files"`
	// Workspaces lists glob patterns (relative to the repository root) that
	// resolve to workspace directories, each with its own .qakit.json. Used by
	// `qakit status/audit/verify --recursive`. Empty means auto-discovery.
	Workspaces []string `json:"workspaces,omitempty"`
	// Extends points at another .qakit.json directory (a strict ancestor,
	// ".." for the monorepo root) whose verify.gates and audit.exclude this
	// manifest inherits when it does not define its own. Requires
	// schemaVersion 2 so older binaries fail loudly instead of silently
	// running without the inherited gates.
	Extends string `json:"extends,omitempty"`
}

// ValidateWorkspaces rejects workspace patterns that are absolute or escape
// the repository root, so a tampered .qakit.json can never point qakit at
// directories outside the monorepo.
func ValidateWorkspaces(patterns []string) error {
	for _, p := range patterns {
		clean := filepath.ToSlash(filepath.Clean(strings.TrimSpace(p)))
		if clean == "" || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
			return fmt.Errorf("invalid workspaces entry %q: must be a relative path or glob inside the repository", p)
		}
	}
	return nil
}

// SHA256Hex returns the lowercase hex-encoded SHA-256 digest of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Load reads .qakit.json from dir.
func Load(dir string) (Manifest, error) {
	p := filepath.Join(dir, FileName)
	raw, err := os.ReadFile(p)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("parse %s: %w", FileName, err)
	}
	if m.SchemaVersion < 1 || m.SchemaVersion > SchemaVersion {
		return Manifest{}, fmt.Errorf("unsupported %s schemaVersion %d (supported: 1..%d); upgrade qakit to read this manifest", FileName, m.SchemaVersion, SchemaVersion)
	}
	if m.Files == nil {
		m.Files = map[string]FileEntry{}
	}
	if err := ValidateWorkspaces(m.Workspaces); err != nil {
		return Manifest{}, fmt.Errorf("parse %s: %w", FileName, err)
	}
	if e := strings.TrimSpace(m.Extends); e != "" {
		if m.SchemaVersion < 2 {
			return Manifest{}, fmt.Errorf("parse %s: \"extends\" requires schemaVersion 2 (got %d); re-save the manifest with a current qakit", FileName, m.SchemaVersion)
		}
		if clean := filepath.ToSlash(filepath.Clean(e)); clean == "." || strings.HasPrefix(clean, "/") {
			return Manifest{}, fmt.Errorf("parse %s: invalid \"extends\" %q: must be a relative path to an ancestor directory", FileName, e)
		}
	}
	return m, nil
}

// Save writes .qakit.json to dir with stable indentation.
func Save(dir string, m Manifest) error {
	if m.SchemaVersion == 0 {
		m.SchemaVersion = SchemaVersion
	}
	if m.SchemaVersion < 1 || m.SchemaVersion > SchemaVersion {
		return fmt.Errorf("unsupported %s schemaVersion %d (supported: 1..%d)", FileName, m.SchemaVersion, SchemaVersion)
	}
	if m.Files == nil {
		m.Files = map[string]FileEntry{}
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", FileName, err)
	}
	data = append(data, '\n')
	return WriteFileAtomic(filepath.Join(dir, FileName), data, 0o644)
}

// WriteFileAtomic writes data to a temporary file in the same directory and renames it
// into place, so readers never observe a partially written file.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".qakit-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		cleanup()
		return err
	}
	if err := renameWithRetry(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}
