// Command bump-version bumps the qakit release version in every release file
// with one command. The current version is read from .qakit.json ("qakitVersion");
// the new version must be strict semver (with or without a leading "v").
//
// Usage:
//
//	go run ./cmd/bump-version 1.14.0
//	go run ./cmd/bump-version v1.14.0 --dry-run
//
// Updated files (text): .qakit.json, CHANGELOG.md, docs/CONTRACTS.md,
// docs/ROADMAP.md, .claude-plugin/plugin.json, .cursor-plugin/plugin.json,
// cmd/qakit/winres/winres.json (both "X.Y.Z" and "X.Y.Z.0" forms).
// The two committed rsrc_windows_*.syso binaries are NOT updated by this tool or
// by the release workflow; regenerate them manually from winres.json before
// releasing.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var semverRe = regexp.MustCompile(`^v?\d+\.\d+\.\d+$`)

// versionKind selects the replacement strategy per file so history is never
// rewritten: docs only get the manifest example bumped, and the CHANGELOG gets
// a fresh heading inserted under [Unreleased] instead of a global ReplaceAll.
type versionKind int

const (
	kindPlain     versionKind = iota // replace every X.Y.Z (and X.Y.Z.0) occurrence
	kindManifest                     // replace only "qakitVersion": "X.Y.Z"
	kindChangelog                    // insert "## [X.Y.Z] — <date>" under ## [Unreleased]
)

type versionFile struct {
	rel  string
	kind versionKind
}

var versionFiles = []versionFile{
	{rel: ".qakit.json", kind: kindPlain},
	{rel: "CHANGELOG.md", kind: kindChangelog},
	{rel: "docs/CONTRACTS.md", kind: kindManifest},
	{rel: "docs/ROADMAP.md", kind: kindManifest},
	{rel: ".claude-plugin/plugin.json", kind: kindPlain},
	{rel: ".cursor-plugin/plugin.json", kind: kindPlain},
	{rel: "cmd/qakit/winres/winres.json", kind: kindPlain},
}

// binaryVersionFiles must be regenerated manually from winres.json.
var binaryVersionFiles = []string{
	"cmd/qakit/rsrc_windows_amd64.syso",
	"cmd/qakit/rsrc_windows_arm64.syso",
}

func currentVersion(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, ".qakit.json"))
	if err != nil {
		return "", err
	}
	var m struct {
		QakitVersion string `json:"qakitVersion"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return "", err
	}
	if !semverRe.MatchString(m.QakitVersion) {
		return "", fmt.Errorf(".qakit.json qakitVersion %q is not strict semver", m.QakitVersion)
	}
	return strings.TrimPrefix(m.QakitVersion, "v"), nil
}

func main() {
	root, _ := os.Getwd()
	os.Exit(run(root, os.Args[1:], time.Now(), os.Stdout, os.Stderr))
}

type plannedWrite struct {
	rel     string
	path    string
	content string
}

// run executes the bump against root and returns the process exit code:
// 0 success, 1 runtime error, 2 usage error. Nothing is written unless every
// file was read and transformed successfully.
func run(root string, args []string, now time.Time, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bump-version", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "Print planned replacements without writing")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: go run ./cmd/bump-version [--dry-run] <new-version>\nExample: go run ./cmd/bump-version 1.14.0\n")
		fs.PrintDefaults()
	}
	// Parse flags before and after the positional version argument.
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(pos) != 1 {
		fs.Usage()
		return 2
	}
	newV := strings.TrimPrefix(pos[0], "v")
	if !semverRe.MatchString(newV) {
		fmt.Fprintf(stderr, "error: %q is not strict semver (want X.Y.Z)\n", pos[0])
		return 2
	}
	oldV, err := currentVersion(root)
	if err != nil {
		fmt.Fprintf(stderr, "error: read current version: %v\n", err)
		return 1
	}
	if oldV == newV {
		fmt.Fprintln(stdout, "already at", newV)
		return 0
	}

	// Phase 1: read and compute every file; abort before writing anything.
	var plan []plannedWrite
	for _, vf := range versionFiles {
		p := filepath.Join(root, filepath.FromSlash(vf.rel))
		raw, err := os.ReadFile(p)
		if err != nil {
			fmt.Fprintf(stderr, "error: read %s: %v\n", vf.rel, err)
			return 1
		}
		var out string
		var n int
		switch vf.kind {
		case kindChangelog:
			out, n = insertChangelogHeading(string(raw), newV, now)
		case kindManifest:
			old := `"qakitVersion": "` + oldV + `"`
			newS := `"qakitVersion": "` + newV + `"`
			n = strings.Count(string(raw), old)
			out = strings.ReplaceAll(string(raw), old, newS)
		default: // kindPlain
			out, n = replaceVersionTokens(string(raw), oldV, newV)
		}
		if n == 0 {
			if vf.kind == kindChangelog {
				fmt.Fprintf(stderr, "error: %s has no \"## [Unreleased]\" heading\n", vf.rel)
			} else {
				fmt.Fprintf(stderr, "error: %s has no occurrence of %s\n", vf.rel, oldV)
			}
			return 1
		}
		fmt.Fprintf(stdout, "%s: %d replacement(s) %s -> %s\n", vf.rel, n, oldV, newV)
		plan = append(plan, plannedWrite{rel: vf.rel, path: p, content: out})
	}

	// Phase 2: write.
	if !*dryRun {
		if err := writeAll(plan); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
	}
	for _, rel := range binaryVersionFiles {
		fmt.Fprintf(stdout, "%s: binary — not updated; regenerate manually from winres.json before release\n", rel)
	}
	if *dryRun {
		fmt.Fprintln(stdout, "dry-run: no files written")
	}
	fmt.Fprintf(stdout, "bumped %d file(s): %s -> %s\n", len(plan), oldV, newV)
	return 0
}

// writeAll writes the planned files in order, stopping at the first failure.
func writeAll(plan []plannedWrite) error {
	for _, w := range plan {
		if err := os.WriteFile(w.path, []byte(w.content), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", w.rel, err)
		}
	}
	return nil
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// replaceVersionTokens replaces whole version tokens oldV (X.Y.Z) and oldV.0
// (X.Y.Z.0) with newV in a single pass, so output is never re-scanned and
// matches inside longer versions (11.1.1, 1.1.10, 0.1.1.1) are skipped.
func replaceVersionTokens(s, oldV, newV string) (string, int) {
	var b strings.Builder
	n, pos := 0, 0
	for {
		i := strings.Index(s[pos:], oldV)
		if i < 0 {
			break
		}
		i += pos
		end := i + len(oldV)
		ok := true
		if i > 0 {
			prev := s[i-1]
			if isDigit(prev) || (prev == '.' && i > 1 && isDigit(s[i-2])) {
				ok = false
			}
		}
		suffix := ""
		if ok && end < len(s) {
			switch {
			case isDigit(s[end]):
				ok = false
			case s[end] == '.' && end+1 < len(s) && isDigit(s[end+1]):
				// Only a standalone ".0" is the four-part form; anything else
				// (".5", ".05", ".0.1") belongs to a longer version.
				if s[end+1] == '0' && !continuesVersion(s, end+2) {
					suffix = ".0"
					end += 2
				} else {
					ok = false
				}
			}
		}
		if !ok {
			b.WriteString(s[pos : i+1])
			pos = i + 1
			continue
		}
		b.WriteString(s[pos:i])
		b.WriteString(newV + suffix)
		n++
		pos = end
	}
	b.WriteString(s[pos:])
	return b.String(), n
}

// continuesVersion reports whether s[i:] extends a version token: a digit, or
// a '.' followed by a digit.
func continuesVersion(s string, i int) bool {
	if i >= len(s) {
		return false
	}
	return isDigit(s[i]) || (s[i] == '.' && i+1 < len(s) && isDigit(s[i+1]))
}

// insertChangelogHeading adds a "## [newV] — <date>" heading directly under
// the "## [Unreleased]" line, keeping the file's line ending. Historical
// headings are never rewritten.
func insertChangelogHeading(content, newV string, now time.Time) (string, int) {
	lines := strings.Split(content, "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) == "## [Unreleased]" {
			cr := ""
			if strings.HasSuffix(l, "\r") {
				cr = "\r"
			}
			heading := fmt.Sprintf("## [%s] — %s", newV, now.UTC().Format("2006-01-02")) + cr
			out := make([]string, 0, len(lines)+2)
			out = append(out, lines[:i]...)
			out = append(out, l, cr, heading)
			out = append(out, lines[i+1:]...)
			return strings.Join(out, "\n"), 1
		}
	}
	return content, 0
}
