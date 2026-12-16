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
// The two committed rsrc_windows_*.syso binaries are NOT text-edited; they are
// regenerated from winres.json by the Windows resource build (go generate /
// goversioninfo) during the release build.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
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

// binaryVersionFiles are regenerated from winres.json at build time.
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
	dryRun := flag.Bool("dry-run", false, "Print planned replacements without writing")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: go run ./cmd/bump-version [--dry-run] <new-version>\nExample: go run ./cmd/bump-version 1.14.0\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	newV := strings.TrimPrefix(flag.Arg(0), "v")
	if !semverRe.MatchString(newV) {
		fmt.Fprintf(os.Stderr, "error: %q is not strict semver (want X.Y.Z)\n", flag.Arg(0))
		os.Exit(2)
	}
	root, _ := os.Getwd()
	oldV, err := currentVersion(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: read current version: %v\n", err)
		os.Exit(1)
	}
	if oldV == newV {
		fmt.Println("already at", newV)
		return
	}

	changed := 0
	for _, vf := range versionFiles {
		p := filepath.Join(root, filepath.FromSlash(vf.rel))
		raw, err := os.ReadFile(p)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: read %s: %v\n", vf.rel, err)
			os.Exit(1)
		}
		var out string
		var n int
		switch vf.kind {
		case kindChangelog:
			out, n = insertChangelogHeading(string(raw), newV)
		case kindManifest:
			old := `"qakitVersion": "` + oldV + `"`
			newS := `"qakitVersion": "` + newV + `"`
			n = strings.Count(string(raw), old)
			out = strings.ReplaceAll(string(raw), old, newS)
		default: // kindPlain
			out = string(raw)
			for _, pair := range [][2]string{{oldV + ".0", newV + ".0"}, {oldV, newV}} {
				c := strings.Count(out, pair[0])
				if c > 0 {
					out = strings.ReplaceAll(out, pair[0], pair[1])
					n += c
				}
			}
		}
		if n == 0 {
			fmt.Fprintf(os.Stderr, "warning: %s has no occurrence of %s\n", vf.rel, oldV)
			continue
		}
		fmt.Printf("%s: %d replacement(s) %s -> %s\n", vf.rel, n, oldV, newV)
		changed++
		if !*dryRun {
			if err := os.WriteFile(p, []byte(out), 0o644); err != nil {
				fmt.Fprintf(os.Stderr, "error: write %s: %v\n", vf.rel, err)
				os.Exit(1)
			}
		}
	}
	for _, rel := range binaryVersionFiles {
		fmt.Printf("%s: binary — regenerate from winres.json during the release build\n", rel)
	}
	if *dryRun {
		fmt.Println("dry-run: no files written")
	}
	fmt.Printf("bumped %d file(s): %s -> %s\n", changed, oldV, newV)
}

// insertChangelogHeading adds a "## [newV] — <today>" heading directly under
// the "## [Unreleased]" line. Historical headings are never rewritten.
func insertChangelogHeading(content, newV string) (string, int) {
	lines := strings.Split(content, "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) == "## [Unreleased]" {
			heading := fmt.Sprintf("## [%s] — %s", newV, time.Now().UTC().Format("2006-01-02"))
			out := make([]string, 0, len(lines)+2)
			out = append(out, lines[:i]...)
			out = append(out, l, "", heading)
			out = append(out, lines[i+1:]...)
			return strings.Join(out, "\n"), 1
		}
	}
	return content, 0
}
