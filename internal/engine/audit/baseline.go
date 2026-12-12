package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// BaselineFileName is the default audit baseline, read from the scanned
// directory when present.
const BaselineFileName = ".qakit.audit-baseline.json"

// BaselineSchemaVersion is the current baseline file format.
const BaselineSchemaVersion = 1

// Baseline records findings accepted as existing debt when the audit was
// adopted, so a legacy repository can enforce "no NEW silent skips" without
// waiving hundreds of old ones first.
type Baseline struct {
	SchemaVersion int             `json:"schemaVersion"`
	Entries       []BaselineEntry `json:"entries"`
}

// BaselineEntry identifies findings by file, rule, and normalized source line,
// never by line number, so unrelated edits above a finding keep it matched.
// Count covers identical lines repeated in one file.
type BaselineEntry struct {
	Path    string `json:"path"`
	Rule    Rule   `json:"rule"`
	Snippet string `json:"snippet"`
	Count   int    `json:"count"`
}

type baselineKey struct {
	path, snippet string
	rule          Rule
}

func keyOf(f Finding) baselineKey {
	return baselineKey{path: f.Path, rule: f.Rule, snippet: normalizeSnippet(f.Snippet)}
}

func normalizeSnippet(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// NewBaseline builds a baseline accepting every failing finding of res.
func NewBaseline(res Result) Baseline {
	counts := map[baselineKey]int{}
	for _, f := range res.Findings {
		counts[keyOf(f)]++
	}
	for _, f := range res.BaselinedFindings {
		counts[keyOf(f)]++
	}
	return baselineFromCounts(counts)
}

// PruneBaseline builds a shrunk baseline containing only the findings that were
// already accepted by the existing baseline (res.BaselinedFindings). Stale
// entries are dropped and new unbaselined findings (res.Findings) are never added.
func PruneBaseline(res Result) Baseline {
	counts := map[baselineKey]int{}
	for _, f := range res.BaselinedFindings {
		counts[keyOf(f)]++
	}
	return baselineFromCounts(counts)
}

func baselineFromCounts(counts map[baselineKey]int) Baseline {
	b := Baseline{SchemaVersion: BaselineSchemaVersion, Entries: make([]BaselineEntry, 0, len(counts))}
	for k, n := range counts {
		b.Entries = append(b.Entries, BaselineEntry{Path: k.path, Rule: k.rule, Snippet: k.snippet, Count: n})
	}
	sort.Slice(b.Entries, func(i, j int) bool {
		a, c := b.Entries[i], b.Entries[j]
		if a.Path != c.Path {
			return a.Path < c.Path
		}
		if a.Rule != c.Rule {
			return a.Rule < c.Rule
		}
		return a.Snippet < c.Snippet
	})
	return b
}

// WriteBaseline writes b as indented JSON to path.
func WriteBaseline(path string, b Baseline) error {
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	if parent := filepath.Dir(path); parent != "" && parent != "." {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	return manifest.WriteFileAtomic(path, append(raw, '\n'), 0o644)
}

// ResolveBaselinePath returns the baseline file for an audit of dir: explicit
// (relative paths resolve against dir) or the default file in dir.
func ResolveBaselinePath(dir, explicit string) string {
	if explicit == "" {
		return filepath.Join(dir, BaselineFileName)
	}
	if filepath.IsAbs(explicit) {
		return explicit
	}
	return filepath.Join(dir, explicit)
}

// LoadBaseline reads a baseline file. A missing file returns (nil, nil).
func LoadBaseline(path string) (*Baseline, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read audit baseline %s: %w", path, err)
	}
	var b Baseline
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("parse audit baseline %s: %w", path, err)
	}
	if b.SchemaVersion != BaselineSchemaVersion {
		return nil, fmt.Errorf("audit baseline %s: unsupported schemaVersion %d (want %d)", path, b.SchemaVersion, BaselineSchemaVersion)
	}
	for i, e := range b.Entries {
		if e.Path == "" || e.Rule == "" || e.Count < 1 {
			return nil, fmt.Errorf("audit baseline %s: entry %d needs path, rule, and count >= 1", path, i)
		}
	}
	return &b, nil
}

// applyBaseline moves findings matched by b out of res.Findings into
// res.BaselinedFindings, consuming one count per match, and records how many
// baseline counts no longer match anything (debt already paid off).
func applyBaseline(res *Result, b *Baseline) {
	remaining := map[baselineKey]int{}
	for _, e := range b.Entries {
		remaining[baselineKey{path: e.Path, rule: e.Rule, snippet: normalizeSnippet(e.Snippet)}] += e.Count
	}
	kept := res.Findings[:0]
	for _, f := range res.Findings {
		k := keyOf(f)
		if remaining[k] > 0 {
			remaining[k]--
			res.BaselinedFindings = append(res.BaselinedFindings, f)
			continue
		}
		kept = append(kept, f)
	}
	res.Findings = kept
	for _, n := range remaining {
		res.StaleBaseline += n
	}
	res.Baselined = len(res.BaselinedFindings)
}
