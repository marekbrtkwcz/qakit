package audit

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// PruneWaiversResult reports the outcome of PruneExpiredWaivers.
type PruneWaiversResult struct {
	Dir          string   `json:"dir"`
	ScannedFiles int      `json:"scannedFiles"`
	Pruned       int      `json:"pruned"` // expired standalone waiver comment lines removed
	Inline       int      `json:"inline"` // expired trailing waiver comments on code lines, left untouched
	FilesChanged []string `json:"filesChanged,omitempty"`
	DryRun       bool     `json:"dryRun"`
}

// PruneExpiredWaivers removes expired `qakit-waiver:` comments from the source
// tree under dir. Only standalone comment lines are deleted; an expired waiver
// trailing on a code line is counted in Inline and left untouched (rewriting
// code lines automatically is never safe). Expired opt-in comments are not
// waivers and are never pruned. With dryRun the result is computed but nothing
// is written.
func PruneExpiredWaivers(dir string, exclude []string, dryRun bool) (PruneWaiversResult, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	excludes := make([]string, 0, len(exclude))
	for _, ex := range exclude {
		ex = strings.Trim(filepath.ToSlash(strings.TrimSpace(ex)), "/")
		if ex != "" {
			excludes = append(excludes, ex)
		}
	}

	res := PruneWaiversResult{Dir: dir, DryRun: dryRun}

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if relSlash == "." {
			return nil
		}
		if d.IsDir() {
			if defaultSkipDirs[d.Name()] || isExcluded(relSlash, d.Name(), excludes) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if isExcluded(relSlash, d.Name(), excludes) {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", relSlash, err)
		}
		if isBinary(data) {
			return nil
		}

		decoded := decodeText(data)
		src := string(decoded)
		lines := splitLines(decoded)
		lang := langForFile(relSlash)
		_, noCommentLines := maskSource(src, lang)
		// Keep the original line terminators so a rewritten file is
		// byte-identical except for the removed comment lines.
		rawLines := strings.SplitAfter(src, "\n")

		res.ScannedFiles++

		keep := make([]bool, len(lines))
		for i := range keep {
			keep[i] = true
		}
		prunedHere := 0
		for i, line := range lines {
			noComment := line
			if i < len(noCommentLines) {
				noComment = noCommentLines[i]
			}
			w, ok := parseWaiverLine(commentOnlyLine(line, noComment, lang))
			if !ok || w.OptIn || !waiverExpired(w, today) {
				continue
			}
			if isCommentOnlyLineAt(lines, noCommentLines, i, lang) {
				keep[i] = false
				prunedHere++
			} else {
				res.Inline++
			}
		}
		if prunedHere == 0 {
			return nil
		}

		var b strings.Builder
		for i, line := range lines {
			if !keep[i] {
				continue
			}
			b.WriteString(line)
			if i < len(rawLines) {
				b.WriteString(strings.TrimPrefix(rawLines[i], line))
			}
		}
		res.Pruned += prunedHere
		res.FilesChanged = append(res.FilesChanged, relSlash)
		if !dryRun {
			if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
				return fmt.Errorf("write %s: %w", relSlash, err)
			}
		}
		return nil
	})
	if err != nil {
		return PruneWaiversResult{}, err
	}
	sort.Strings(res.FilesChanged)
	return res, nil
}

// waiverExpired reports whether a parsed waiver is past its expires date.
// Waivers without a valid expires date are invalid, not expired, and are
// never pruned here.
func waiverExpired(w *Waiver, today time.Time) bool {
	if w.Expires == "" {
		return false
	}
	exp, err := time.Parse("2006-01-02", w.Expires)
	if err != nil {
		return false
	}
	return exp.Before(today)
}
