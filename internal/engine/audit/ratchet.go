package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	pyFailUnderRe      = regexp.MustCompile(`(?m)^\s*fail_under\s*=\s*(\d+(?:\.\d+)?)`)
	jsCoverageBlockRe  = regexp.MustCompile(`(?s)(?:coverageThreshold|thresholds)\s*:\s*\{`)
	jsThresholdFieldRe = regexp.MustCompile(`["']?(lines|branches|functions|statements)["']?\s*:\s*(\d+(?:\.\d+)?)`)
)

// runRatchet compares coverage thresholds, baseline debt count, and waiver
// count in dir against baseRef (default "HEAD", or merge-base(since, HEAD)
// when since is set). Any regression is returned as a RuleRatchetRegression
// finding so the audit fails deterministically regardless of client hooks.
func runRatchet(dir, since string, excludes []string, baselinePath string, currentWaivers int) ([]Finding, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	git := func(args ...string) ([]byte, error) {
		full := append([]string{"-C", dir, "-c", "core.quotePath=false"}, args...)
		cmd := exec.CommandContext(ctx, "git", full...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			subcmd := gitSubcommand(args)
			if msg := strings.TrimSpace(stderr.String()); msg != "" {
				return nil, fmt.Errorf("git %s: %w: %s", subcmd, err, msg)
			}
			return nil, fmt.Errorf("git %s: %w", subcmd, err)
		}
		return out, nil
	}

	var baseRef string
	if strings.TrimSpace(since) != "" {
		if strings.HasPrefix(since, "-") {
			return nil, fmt.Errorf("refusing unsafe --since value %q: ref must not start with '-'", since)
		}
		commitOut, err := git("rev-parse", "--verify", "--quiet", "--end-of-options", since+"^{commit}")
		if err != nil {
			return nil, fmt.Errorf("ratchet base %q not found: %w", since, err)
		}
		baseOut, err := git("merge-base", "--end-of-options", strings.TrimSpace(string(commitOut)), "HEAD")
		if err != nil {
			return nil, fmt.Errorf("no merge base between %q and HEAD: %w", since, err)
		}
		baseRef = strings.TrimSpace(string(baseOut))
	} else {
		headOut, err := git("rev-parse", "--verify", "--quiet", "HEAD")
		if err != nil {
			return nil, fmt.Errorf("ratchet requires a git repository with at least one commit: %w", err)
		}
		baseRef = strings.TrimSpace(string(headOut))
	}

	var findings []Finding

	// 1. Coverage thresholds ratchet on tracked config files.
	trackedOut, err := git("ls-tree", "-r", "--name-only", baseRef)
	if err != nil {
		return nil, err
	}
	for _, rel := range strings.Split(strings.TrimSpace(string(trackedOut)), "\n") {
		rel = strings.TrimSpace(rel)
		if rel == "" || !isCoverageConfigFile(strings.ToLower(rel)) || isExcluded(rel, path.Base(rel), excludes) {
			continue
		}
		baseData, err := git("show", baseRef+":"+rel)
		if err != nil {
			continue
		}
		baseThresholds := extractCoverageThresholds(rel, baseData)
		if len(baseThresholds) == 0 {
			continue
		}
		curData, readErr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if readErr != nil {
			// File was deleted: every threshold in it was removed.
			for metric, prev := range baseThresholds {
				findings = append(findings, Finding{
					Path:    rel,
					Line:    1,
					Rule:    RuleRatchetRegression,
					Status:  StatusUnwaived,
					Snippet: fmt.Sprintf("ratchet: %s coverage threshold %g removed (file deleted)", metric, prev),
				})
			}
			continue
		}
		curThresholds := extractCoverageThresholds(rel, curData)
		for metric, prev := range baseThresholds {
			cur, ok := curThresholds[metric]
			if !ok {
				findings = append(findings, Finding{
					Path:    rel,
					Line:    1,
					Rule:    RuleRatchetRegression,
					Status:  StatusUnwaived,
					Snippet: fmt.Sprintf("ratchet: %s coverage threshold %g was removed", metric, prev),
				})
				continue
			}
			if cur < prev {
				findings = append(findings, Finding{
					Path:    rel,
					Line:    thresholdLineNumber(curData, metric),
					Rule:    RuleRatchetRegression,
					Status:  StatusUnwaived,
					Snippet: fmt.Sprintf("ratchet: %s coverage threshold lowered from %g to %g", metric, prev, cur),
				})
			}
		}
	}

	// 2. Audit baseline count ratchet (baseline may only shrink, never grow).
	resolvedBaseline := ResolveBaselinePath(dir, baselinePath)
	relBaseline := BaselineFileName
	if r, rerr := filepath.Rel(dir, resolvedBaseline); rerr == nil && !strings.HasPrefix(r, "..") {
		relBaseline = filepath.ToSlash(r)
	}
	if baseBaselineRaw, err := git("show", baseRef+":"+relBaseline); err == nil {
		baseCount := baselineTotalCount(baseBaselineRaw)
		if curBaselineRaw, readErr := os.ReadFile(resolvedBaseline); readErr == nil {
			curCount := baselineTotalCount(curBaselineRaw)
			if curCount > baseCount {
				findings = append(findings, Finding{
					Path:    relBaseline,
					Line:    1,
					Rule:    RuleRatchetRegression,
					Status:  StatusUnwaived,
					Snippet: fmt.Sprintf("ratchet: audit baseline debt grew from %d to %d entries", baseCount, curCount),
				})
			}
		}
	}

	// 3. Active waiver count ratchet.
	baseWaivers := countWaiversAtRef(ctx, dir, baseRef, excludes)
	if currentWaivers > baseWaivers {
		findings = append(findings, Finding{
			Path:    ".",
			Line:    1,
			Rule:    RuleRatchetRegression,
			Status:  StatusUnwaived,
			Snippet: fmt.Sprintf("ratchet: active qakit-waiver count grew from %d to %d", baseWaivers, currentWaivers),
		})
	}

	return findings, nil
}

func isCoverageConfigFile(lower string) bool {
	base := path.Base(lower)
	switch base {
	case "pyproject.toml", "setup.cfg", ".coveragerc", "package.json":
		return true
	}
	return strings.HasPrefix(base, "vitest.config.") || strings.HasPrefix(base, "jest.config.")
}

func extractCoverageThresholds(relSlash string, data []byte) map[string]float64 {
	out := map[string]float64{}
	lower := strings.ToLower(path.Base(relSlash))
	text := string(data)

	if lower == "pyproject.toml" || lower == "setup.cfg" || lower == ".coveragerc" {
		if m := pyFailUnderRe.FindStringSubmatch(text); len(m) == 2 {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil {
				out["fail_under"] = v
			}
		}
		return out
	}

	// JS/TS config or package.json: look for coverageThreshold / thresholds block.
	loc := jsCoverageBlockRe.FindStringIndex(text)
	if loc == nil {
		return out
	}
	// Scan up to the matching closing brace (depth-tracked) so unrelated fields don't match.
	start := loc[1] - 1
	depth := 0
	end := len(text)
	for i := start; i < len(text); i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				end = i + 1
				i = len(text)
			}
		}
	}
	block := text[start:end]
	for _, m := range jsThresholdFieldRe.FindAllStringSubmatch(block, -1) {
		if v, err := strconv.ParseFloat(m[2], 64); err == nil {
			out[m[1]] = v
		}
	}
	return out
}

func thresholdLineNumber(data []byte, metric string) int {
	needle := metric
	for idx, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, needle) {
			return idx + 1
		}
	}
	return 1
}

func baselineTotalCount(raw []byte) int {
	var b Baseline
	if err := json.Unmarshal(raw, &b); err != nil {
		return 0
	}
	total := 0
	for _, e := range b.Entries {
		if e.Count > 0 {
			total += e.Count
		} else {
			total++
		}
	}
	return total
}

func countWaiversAtRef(ctx context.Context, dir, ref string, excludes []string) int {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "-c", "core.quotePath=false", "grep", "-i", "-n", "qakit-waiver:", ref)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	prefix := ref + ":"
	count := 0
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		rest := strings.TrimPrefix(line, prefix)
		rel, _, ok := strings.Cut(rest, ":")
		if !ok || rel == "" {
			continue
		}
		if isExcluded(rel, path.Base(rel), excludes) || len(rulesForFile(rel)) == 0 {
			continue
		}
		count++
	}
	return count
}
