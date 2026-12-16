package engine

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/engine/verify"
)

// DefaultTracePlansDir is the default directory (relative to Dir) scanned by Trace.
const DefaultTracePlansDir = "docs/test-plans"

var traceScenarioIDRe = regexp.MustCompile(`\b((?:CP|NB|SD)-[0-9]{2,})\b`)

var traceSkipDirs = map[string]bool{
	".git":         true,
	".hg":          true,
	".svn":         true,
	".agents":      true,
	".claude":      true,
	".vibe":        true,
	".venv":        true,
	"venv":         true,
	"__pycache__":  true,
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	"coverage":     true,
	".next":        true,
	".nuxt":        true,
	".cache":       true,
	"target":       true,
}

// TraceOptions configures `qakit trace` plan-to-test traceability verification.
type TraceOptions struct {
	Dir      string
	PlansDir string // default DefaultTracePlansDir (relative to Dir unless absolute)
	Strict   bool   // fail on uncovered NB-*/SD-* scenarios as well as CP-*
	// Since is one git ref scoping the PR view: only scenarios whose plan file
	// changed since the ref are reported as uncovered, while orphaned test IDs
	// (referenced in test code but absent from every plan) are always reported.
	Since string
}

// TraceScenario summarizes one scenario ID across test plans and test source files.
type TraceScenario struct {
	ID        string   `json:"id"`
	Prefix    string   `json:"prefix"` // CP | NB | SD
	PlanFiles []string `json:"planFiles,omitempty"`
	TestRefs  []string `json:"testRefs,omitempty"` // relative path:line
}

// TraceResult summarizes scenario traceability between test plans and test code.
type TraceResult struct {
	Dir          string          `json:"dir"`
	PlansDir     string          `json:"plansDir"`
	Since        string          `json:"since,omitempty"`
	PlanFiles    int             `json:"planFiles"`
	TestFiles    int             `json:"testFiles"`
	TotalPlanned int             `json:"totalPlanned"`
	CoveredCount int             `json:"coveredCount"`
	CoveragePct  float64         `json:"coveragePct"`
	Passed       bool            `json:"passed"`
	Covered      []TraceScenario `json:"covered,omitempty"`
	Uncovered    []TraceScenario `json:"uncovered,omitempty"`
	Orphaned     []TraceScenario `json:"orphaned,omitempty"`
}

// Trace scans markdown test plans under PlansDir (excluding TEMPLATE.md) for
// scenario IDs (CP-*, NB-*, SD-*) and cross-references them against test files
// in Dir. Missing CP-* scenarios and orphaned test IDs (referenced in tests
// but absent from every plan) fail by default; Strict also fails on missing
// NB-*/SD-* scenarios. With Since, only scenarios whose plan file changed
// since the ref count as uncovered (PR view).
func Trace(opts TraceOptions) (TraceResult, error) {
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		dir = "."
	}
	info, err := os.Stat(dir)
	if err != nil {
		return TraceResult{}, fmt.Errorf("stat target dir %s: %w", dir, err)
	}
	if !info.IsDir() {
		return TraceResult{}, fmt.Errorf("target path %s is not a directory", dir)
	}

	plansDir := strings.TrimSpace(opts.PlansDir)
	if plansDir == "" {
		plansDir = DefaultTracePlansDir
	}
	plansAbs := plansDir
	if !filepath.IsAbs(plansAbs) {
		plansAbs = filepath.Join(dir, filepath.FromSlash(plansDir))
	}

	res := TraceResult{
		Dir:      dir,
		PlansDir: filepath.ToSlash(plansDir),
		Since:    strings.TrimSpace(opts.Since),
		Passed:   true,
	}

	// With --since, resolve the changed files once: plan files in the diff
	// scope the "uncovered" report to scenarios this PR touched.
	var changed map[string]bool
	if res.Since != "" {
		files, cerr := verify.ChangedFilesIn(dir, res.Since)
		if cerr != nil {
			return TraceResult{}, fmt.Errorf("resolve --since %s: %w", res.Since, cerr)
		}
		changed = map[string]bool{}
		for _, f := range files {
			changed[filepath.ToSlash(f)] = true
		}
	}

	planned := map[string]map[string]bool{} // id -> set of plan rel paths
	plannedChanged := map[string]bool{}     // id -> any plan file changed since the ref
	if pInfo, statErr := os.Stat(plansAbs); statErr == nil && pInfo.IsDir() {
		err = filepath.WalkDir(plansAbs, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				if traceSkipDirs[d.Name()] {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
				return nil
			}
			if strings.EqualFold(d.Name(), "TEMPLATE.md") {
				return nil
			}
			data, rerr := os.ReadFile(p)
			if rerr != nil {
				return fmt.Errorf("read plan %s: %w", p, rerr)
			}
			res.PlanFiles++
			rel, rerr := filepath.Rel(dir, p)
			if rerr != nil {
				rel = p
			}
			relSlash := filepath.ToSlash(rel)
			for _, m := range traceScenarioIDRe.FindAllStringSubmatch(string(data), -1) {
				id := m[1]
				if planned[id] == nil {
					planned[id] = map[string]bool{}
				}
				planned[id][relSlash] = true
				if changed[relSlash] {
					plannedChanged[id] = true
				}
			}
			return nil
		})
		if err != nil {
			return TraceResult{}, err
		}
	}

	testRefs := map[string][]string{} // id -> []"rel:line"
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if p != dir && traceSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if !isTraceTestFile(relSlash) {
			return nil
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			return fmt.Errorf("read test file %s: %w", relSlash, rerr)
		}
		res.TestFiles++
		lines := strings.Split(string(data), "\n")
		for idx, line := range lines {
			matches := traceScenarioIDRe.FindAllStringSubmatch(line, -1)
			if len(matches) == 0 {
				continue
			}
			seenLine := map[string]bool{}
			for _, m := range matches {
				id := m[1]
				if seenLine[id] {
					continue
				}
				seenLine[id] = true
				testRefs[id] = append(testRefs[id], fmt.Sprintf("%s:%d", relSlash, idx+1))
			}
		}
		return nil
	})
	if err != nil {
		return TraceResult{}, err
	}

	plannedIDs := sortedStringKeys(planned)
	res.TotalPlanned = len(plannedIDs)
	for _, id := range plannedIDs {
		sc := TraceScenario{
			ID:        id,
			Prefix:    scenarioPrefix(id),
			PlanFiles: sortedBoolKeys(planned[id]),
			TestRefs:  testRefs[id],
		}
		if len(sc.TestRefs) > 0 {
			res.Covered = append(res.Covered, sc)
			res.CoveredCount++
			continue
		}
		// With --since, scenarios from untouched plan files were already
		// uncovered before this PR — only newly added/changed scenarios count.
		if changed != nil && !plannedChanged[id] {
			continue
		}
		res.Uncovered = append(res.Uncovered, sc)
		if sc.Prefix == "CP" || opts.Strict {
			res.Passed = false
		}
	}

	for id, refs := range testRefs {
		if _, ok := planned[id]; ok {
			continue
		}
		res.Orphaned = append(res.Orphaned, TraceScenario{
			ID:       id,
			Prefix:   scenarioPrefix(id),
			TestRefs: refs,
		})
	}
	sort.Slice(res.Orphaned, func(i, j int) bool { return res.Orphaned[i].ID < res.Orphaned[j].ID })
	// Orphaned IDs are broken references (a test points at a scenario that no
	// plan declares, e.g. removed in this PR) — they always fail.
	if len(res.Orphaned) > 0 {
		res.Passed = false
	}

	if res.TotalPlanned > 0 {
		res.CoveragePct = math.Round((float64(res.CoveredCount)/float64(res.TotalPlanned))*1000) / 10
	}
	return res, nil
}

func isTraceTestFile(relSlash string) bool {
	lower := strings.ToLower(relSlash)
	base := filepath.Base(lower)
	switch {
	case strings.HasSuffix(base, "_test.go"):
		return true
	case strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py"):
		return true
	case strings.HasSuffix(base, "_test.py"):
		return true
	case strings.HasSuffix(base, ".feature"):
		return true
	case strings.HasSuffix(base, "test.java") || strings.HasSuffix(base, "tests.java"):
		return true
	case strings.HasSuffix(base, "test.cs") || strings.HasSuffix(base, "tests.cs"):
		return true
	}
	ext := filepath.Ext(base)
	switch ext {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		stem := strings.TrimSuffix(base, ext)
		if strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec") {
			return true
		}
	}
	return false
}

func scenarioPrefix(id string) string {
	if idx := strings.IndexByte(id, '-'); idx > 0 {
		return id[:idx]
	}
	return ""
}

func sortedStringKeys(m map[string]map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedBoolKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
