package engine

import (
	"fmt"
	"strings"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// DiffOptions configures the read-only diff preview.
type DiffOptions struct {
	Dir string
	// OverlayApprover approves fetching the overlay source from .qakit.json.
	OverlayApprover OverlayApprover
}

// DiffEntry holds the unified diff for one drifted file.
type DiffEntry struct {
	Path    string    `json:"path"`
	State   FileState `json:"state"`
	Managed bool      `json:"managed"`
	Diff    string    `json:"diff"`
}

// DiffResult summarizes differences between disk files and current embedded assets.
type DiffResult struct {
	Dir      string      `json:"dir"`
	Preset   string      `json:"preset"`
	Modules  []string    `json:"modules,omitempty"`
	Adapters []string    `json:"adapters"`
	Entries  []DiffEntry `json:"entries"`
}

// Diff computes unified diffs for all drifted files (modified, outdated, missing, orphaned)
// relative to .qakit.json and current embedded assets without modifying disk.
func Diff(opts DiffOptions) (DiffResult, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	defer lockDir(opts.Dir)()

	prev, err := manifest.Load(opts.Dir)
	if err != nil {
		return DiffResult{}, fmt.Errorf("load %s (run 'qakit init' first): %w", manifest.FileName, err)
	}

	var pinned string
	if strings.TrimSpace(prev.Overlay) != "" {
		var perr error
		pinned, perr = pinnedOverlayCommit(opts.Dir, &prev)
		if perr != nil {
			return DiffResult{}, perr
		}
	}

	adapterNames, modules, paths, byPath, _, err := renderPlannedFilesForDir(opts.Dir, prev.Preset, prev.Modules, prev.Adapters, "", prev.Overlay, opts.OverlayApprover, pinned)
	if err != nil {
		return DiffResult{}, err
	}

	res := DiffResult{
		Dir:      opts.Dir,
		Preset:   prev.Preset,
		Modules:  modules,
		Adapters: adapterNames,
		Entries:  []DiffEntry{},
	}

	entries, err := computeDrift(opts.Dir, paths, byPath, prev)
	if err != nil {
		return DiffResult{}, err
	}
	for _, e := range entries {
		switch e.State {
		case StatusMissing:
			res.Entries = append(res.Entries, DiffEntry{
				Path:    e.RelPath,
				State:   StatusMissing,
				Managed: e.Managed,
				Diff:    unifiedDiff(e.RelPath, "", string(e.Planned)),
			})
		case StatusOutdated, StatusModified:
			res.Entries = append(res.Entries, DiffEntry{
				Path:    e.RelPath,
				State:   e.State,
				Managed: e.Managed,
				Diff:    unifiedDiff(e.RelPath, string(normalizeEOL(e.Disk)), string(e.Planned)),
			})
		}
	}

	planned := make(map[string]bool, len(paths))
	for _, p := range paths {
		planned[p] = true
	}
	for _, relPath := range orphanPaths(prev, planned) {
		entry := prev.Files[relPath]
		fullPath, err := safeJoin(opts.Dir, relPath)
		if err != nil {
			return DiffResult{}, err
		}
		disk, exists, err := readIfExists(fullPath)
		if err != nil {
			return DiffResult{}, fmt.Errorf("read %s: %w", relPath, err)
		}
		diskText := ""
		if exists {
			diskText = string(normalizeEOL(disk))
		}
		res.Entries = append(res.Entries, DiffEntry{
			Path:    relPath,
			State:   StatusOrphaned,
			Managed: entry.Managed,
			Diff:    unifiedDiff(relPath, diskText, ""),
		})
	}

	return res, nil
}

const diffContextLines = 3

type diffOp struct {
	kind byte // ' ', '-', '+'
	line string
}

// unifiedDiff renders a standard contextual unified diff between diskText (a/) and targetText (b/).
func unifiedDiff(relPath, diskText, targetText string) string {
	a := splitLines(diskText)
	b := splitLines(targetText)

	ops := diffLines(a, b)
	oldLineAt := make([]int, len(ops)+1)
	newLineAt := make([]int, len(ops)+1)
	oldLine, newLine := 1, 1
	for i, op := range ops {
		oldLineAt[i] = oldLine
		newLineAt[i] = newLine
		switch op.kind {
		case ' ':
			oldLine++
			newLine++
		case '-':
			oldLine++
		case '+':
			newLine++
		}
	}
	oldLineAt[len(ops)] = oldLine
	newLineAt[len(ops)] = newLine

	type hunkRange struct{ start, end int }
	var hunks []hunkRange
	for i, op := range ops {
		if op.kind == ' ' {
			continue
		}
		start := i - diffContextLines
		if start < 0 {
			start = 0
		}
		end := i + diffContextLines + 1
		if end > len(ops) {
			end = len(ops)
		}
		if len(hunks) > 0 && start <= hunks[len(hunks)-1].end {
			hunks[len(hunks)-1].end = end
		} else {
			hunks = append(hunks, hunkRange{start: start, end: end})
		}
	}
	if len(hunks) == 0 {
		if diskText == targetText {
			return ""
		}
		// Only trailing-newline presence differs; emit a minimal hunk on the last line
		// so Diff never returns an empty patch for a modified/outdated file.
		var sb strings.Builder
		fmt.Fprintf(&sb, "--- a/%s\n+++ b/%s\n", relPath, relPath)
		if len(a) > 0 {
			lastLine := len(a)
			fmt.Fprintf(&sb, "@@ -%d,1 +%d,1 @@\n", lastLine, lastLine)
			fmt.Fprintf(&sb, "-%s\n", a[lastLine-1])
			if !strings.HasSuffix(diskText, "\n") {
				sb.WriteString("\\ No newline at end of file\n")
			}
			fmt.Fprintf(&sb, "+%s\n", b[lastLine-1])
			if !strings.HasSuffix(targetText, "\n") {
				sb.WriteString("\\ No newline at end of file\n")
			}
		}
		return sb.String()
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "--- a/%s\n+++ b/%s\n", relPath, relPath)
	for _, h := range hunks {
		oldCount, newCount := 0, 0
		for _, op := range ops[h.start:h.end] {
			switch op.kind {
			case ' ':
				oldCount++
				newCount++
			case '-':
				oldCount++
			case '+':
				newCount++
			}
		}
		oldStart := oldLineAt[h.start]
		if oldCount == 0 {
			oldStart--
		}
		newStart := newLineAt[h.start]
		if newCount == 0 {
			newStart--
		}
		fmt.Fprintf(&sb, "@@ -%d,%d +%d,%d @@\n", oldStart, oldCount, newStart, newCount)
		for _, op := range ops[h.start:h.end] {
			sb.WriteByte(op.kind)
			sb.WriteString(op.line)
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n")
}

// defaultMaxLCSCells caps the LCS DP matrix; larger inputs fall back to a
// linear replace diff.
const defaultMaxLCSCells = 4_000_000

// diffLines computes an LCS-based line diff between a and b, falling back to a
// linear replace diff when the DP matrix would exceed defaultMaxLCSCells.
func diffLines(a, b []string) []diffOp {
	return diffLinesWithLimit(a, b, defaultMaxLCSCells)
}

func diffLinesWithLimit(a, b []string, maxCells int) []diffOp {
	n, m := len(a), len(b)
	if n > 0 && m > 0 && n > maxCells/m {
		ops := make([]diffOp, 0, n+m)
		for _, line := range a {
			ops = append(ops, diffOp{kind: '-', line: line})
		}
		for _, line := range b {
			ops = append(ops, diffOp{kind: '+', line: line})
		}
		return ops
	}
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	ops := make([]diffOp, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			ops = append(ops, diffOp{kind: ' ', line: a[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			ops = append(ops, diffOp{kind: '-', line: a[i]})
			i++
		default:
			ops = append(ops, diffOp{kind: '+', line: b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, diffOp{kind: '-', line: a[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, diffOp{kind: '+', line: b[j]})
	}
	return ops
}
