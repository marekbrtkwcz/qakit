package audit

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// changedLinesSince returns a map of file -> set of added/modified line
// numbers (1-based) changed since the given ref, with paths relative to dir
// (so they match the audit's relSlash paths even when --dir is a subdirectory
// of the git work tree).
//
// The ref is resolved to a commit and then to its merge base with HEAD (the
// same base `since...HEAD` uses). A single `git diff <base>` against the
// working tree covers committed, staged and unstaged changes at once, and its
// "+" hunks are in working-tree line numbers, the same coordinates the audit
// scans. Untracked files count as entirely changed.
//
// Every git failure is an error: an unknown ref (a typo, or a ref missing from
// a shallow CI clone) must fail the audit, never turn it silently clean. A ref
// starting with '-' is rejected (it would be parsed as a git option such as
// --output=/path), and --end-of-options guards every call as well.
func changedLinesSince(dir, since string) (map[string]map[int]bool, error) {
	since = strings.TrimSpace(since)
	if since == "" {
		return nil, fmt.Errorf("empty --since ref")
	}
	if strings.HasPrefix(since, "-") {
		return nil, fmt.Errorf("refusing unsafe --since value %q: ref must not start with '-'", since)
	}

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

	if _, err := git("rev-parse", "--show-toplevel"); err != nil {
		return nil, fmt.Errorf("%w (is %s inside a git work tree?)", err, dir)
	}
	commitOut, err := git("rev-parse", "--verify", "--quiet", "--end-of-options", since+"^{commit}")
	if err != nil {
		return nil, fmt.Errorf("unknown git ref %q (in a shallow clone, fetch it first): %w", since, err)
	}
	baseOut, err := git("merge-base", "--end-of-options", strings.TrimSpace(string(commitOut)), "HEAD")
	if err != nil {
		return nil, fmt.Errorf("no merge base between %q and HEAD: %w", since, err)
	}
	base := strings.TrimSpace(string(baseOut))

	// --relative limits the diff to dir and makes its paths dir-relative.
	// Force standard a/ and b/ prefixes regardless of user gitconfig
	// (diff.noprefix, diff.mnemonicPrefix) so parseDiffLines always matches.
	diffOut, err := git("-c", "diff.noprefix=false", "-c", "diff.mnemonicPrefix=false",
		"diff", "--no-ext-diff", "--no-color", "--unified=0", "--relative",
		"--src-prefix=a/", "--dst-prefix=b/", "--end-of-options", base)
	if err != nil {
		return nil, err
	}
	res := parseDiffLines(string(diffOut))

	// Untracked files: every line counts as changed. ls-files run in dir
	// lists only paths under dir, relative to it.
	untracked, err := git("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	for _, rel := range strings.Split(strings.TrimRight(string(untracked), "\x00"), "\x00") {
		if rel == "" {
			continue
		}
		// Sentinel line 0 means "every line in this untracked file is changed",
		// avoiding reading arbitrary/large/binary untracked files into memory.
		res[rel] = map[int]bool{0: true}
	}

	return res, nil
}

// parseDiffLines parses unified diff output with --unified=0 and extracts
// added line numbers per file. Only `+++ b/<path>` and `@@ ... +<start>,<count> @@`
// hunks are considered; context lines are absent with -U0.
func parseDiffLines(diff string) map[string]map[int]bool {
	res := map[string]map[int]bool{}
	var current string
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+++ ") {
			// "+++ b/<path>" names the new file; "+++ /dev/null" (deletion)
			// ends the previous file so no later hunk is attributed to it.
			current = ""
			if path, ok := strings.CutPrefix(line, "+++ b/"); ok {
				current = path
			}
			if current != "" && res[current] == nil {
				res[current] = map[int]bool{}
			}
			continue
		}
		if current == "" || !strings.HasPrefix(line, "@@") {
			continue
		}
		// @@ -a,b +c,d @@  -> added lines are c..c+d-1 (",d" omitted means 1)
		start, count, ok := parseHunkNewRange(line)
		if !ok {
			continue
		}
		for i := 0; i < count; i++ {
			res[current][start+i] = true
		}
	}
	return res
}

// parseHunkNewRange extracts the new-file range "+c,d" from a hunk header
// "@@ -a,b +c,d @@". It reports false for a malformed header.
func parseHunkNewRange(header string) (start, count int, ok bool) {
	fields := strings.Fields(header)
	if len(fields) < 3 || fields[0] != "@@" || !strings.HasPrefix(fields[2], "+") {
		return 0, 0, false
	}
	startRaw, countRaw, hasCount := strings.Cut(fields[2][1:], ",")
	start, err := strconv.Atoi(startRaw)
	if err != nil || start < 0 {
		return 0, 0, false
	}
	count = 1
	if hasCount {
		if count, err = strconv.Atoi(countRaw); err != nil || count < 0 {
			return 0, 0, false
		}
	}
	return start, count, true
}

// filterChanged keeps only findings whose line is in the changed set.
func filterChanged(findings []Finding, changed map[int]bool) []Finding {
	if changed == nil {
		return nil
	}
	if changed[0] {
		return findings
	}
	var out []Finding
	for _, f := range findings {
		if changed[f.Line] {
			out = append(out, f)
		}
	}
	return out
}

func gitSubcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		if args[i] == "-c" || args[i] == "-C" {
			i++
			continue
		}
		if !strings.HasPrefix(args[i], "-") {
			return args[i]
		}
	}
	if len(args) > 0 {
		return args[0]
	}
	return ""
}
