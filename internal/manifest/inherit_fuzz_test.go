package manifest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// fuzzRepo scaffolds a two-level monorepo: root and the intermediate `a/`
// both carry a manifest (gates and excludes), and the workspace points its
// "extends" at the fuzzed value. Because the workspace sits two levels below
// the root, ".." links to `a/` and "../.." links to the root, so both a
// single-hop and a multi-hop chain are exercisable.
func fuzzRepo(t *testing.T, extends string) string {
	t.Helper()
	root := t.TempDir()
	mid := filepath.Join(root, "a")
	ws := filepath.Join(mid, "b")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatalf("cannot create workspace dir: %v", err)
	}
	base := func(gate, exclude string) manifest.Manifest {
		return manifest.Manifest{
			SchemaVersion: manifest.SchemaVersion,
			QakitVersion:  "0.5.0",
			Preset:        "ai-overlay",
			Adapters:      []string{"agy"},
			Verify: &manifest.VerifyConfig{Gates: []manifest.VerifyGate{
				{Name: gate, Command: []string{"true"}},
			}},
			Audit: &manifest.AuditConfig{Exclude: []string{exclude}},
			Files: map[string]manifest.FileEntry{},
		}
	}
	if err := manifest.Save(root, base("root-gate", "generated/")); err != nil {
		t.Fatalf("cannot save root manifest: %v", err)
	}
	if err := manifest.Save(mid, base("mid-gate", "mid-only/")); err != nil {
		t.Fatalf("cannot save intermediate manifest: %v", err)
	}
	wsManifest := manifest.Manifest{
		SchemaVersion: manifest.SchemaVersion,
		QakitVersion:  "0.5.0",
		Preset:        "ai-overlay",
		Adapters:      []string{"agy"},
		Extends:       extends,
		// "generated/" duplicates the root entry so dedup is exercised on
		// every accepted input; "own/" is unique to the workspace.
		Audit: &manifest.AuditConfig{Exclude: []string{"generated/", "own/"}},
		Files: map[string]manifest.FileEntry{},
	}
	if err := manifest.Save(ws, wsManifest); err != nil {
		t.Fatalf("cannot save workspace manifest: %v", err)
	}
	return ws
}

// FuzzResolveInheritance drives the whole inheritance resolution with an
// arbitrary "extends" value from a tampered manifest: the resolution must
// either fail loudly or return a chain of the workspace and its strict
// ancestors, a verify source from that chain, and a deduplicated exclude
// union. It never panics and never pulls configuration from outside the
// monorepo.
func FuzzResolveInheritance(f *testing.F) {
	for _, s := range []string{
		"..",         // single hop to a/: valid chain
		"../..",      // two hops to the root: valid chain
		"../../..",   // overshoots the root: rejected (no manifest above)
		".",          // self-link, rejected
		"a",          // a child directory of the workspace: rejected as non-ancestor
		"a/../..",    // cleans to "..": the intermediate manifest
		"/abs",       // absolute, rejected at Load
		`C:\x`,       // Windows drive, rejected at Load
		`..\..`,      // backslash variant
		"....",       // not an escape: a directory literally named "...."
		"//x",        // absolute-ish
		"~",          // just a relative name here
		"a//b",       // double slash
		"./..",       // cleans to ".."
		" ../ ",      // surrounding whitespace
		"..\\..\\..", // multi-level backslash
		"\x00",       // NUL byte
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, extends string) {
		ws := fuzzRepo(t, extends)
		inh, err := manifest.ResolveInheritance(ws)
		if err != nil {
			return // a loud rejection is a valid outcome for hostile input
		}

		// Every chain entry must be the workspace itself or a strict
		// ancestor of it: inheritance can never reach outside the monorepo.
		for _, d := range inh.Chain {
			if !isSelfOrStrictAncestor(d, ws) {
				t.Fatalf("extends %q: chain entry %q escapes workspace %q", extends, d, ws)
			}
		}
		if len(inh.Chain) == 0 {
			t.Fatalf("extends %q: an accepted run must report its chain", extends)
		}
		if inh.VerifyFrom != "" && !chainContains(inh.Chain, inh.VerifyFrom) {
			t.Fatalf("extends %q: verify source %q is not on the chain %v", extends, inh.VerifyFrom, inh.Chain)
		}
		// The exclude union is deduplicated: the root and the workspace both
		// list "generated/", so it may appear at most once.
		seen := map[string]int{}
		for _, ex := range inh.AuditExclude {
			seen[ex]++
			if seen[ex] > 1 {
				t.Fatalf("extends %q: exclude %q appears %d times", extends, ex, seen[ex])
			}
		}
		// Whatever the chain, the union keeps the workspace's own entry
		// (normalized: trailing slashes trimmed) and never invents one.
		if !excludeSeen(inh.AuditExclude, "own") {
			t.Fatalf("extends %q: the union lost the workspace's own exclude, got %v", extends, inh.AuditExclude)
		}
	})
}

// FuzzExtendsLoadValidation writes a schemaVersion 1 manifest with an
// arbitrary non-empty "extends" and asserts Load refuses it: an older
// binary would silently ignore the field and run without the inherited
// gates, so the schema guard must hold for every input. (Empty and
// whitespace-only values mean "no inheritance" and stay legal on v1.)
func FuzzExtendsLoadValidation(f *testing.F) {
	for _, s := range []string{"..", "../..", "/abs", `C:\x`, "a", "....", "..\\..", "\x00", " ", "\t.."} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, extends string) {
		if strings.TrimSpace(extends) == "" {
			return // empty extends means "no inheritance", legal on schemaVersion 1
		}
		dir := t.TempDir()
		m := manifest.Manifest{
			SchemaVersion: 1,
			QakitVersion:  "0.5.0",
			Preset:        "ai-overlay",
			Adapters:      []string{"agy"},
			Extends:       extends,
			Files:         map[string]manifest.FileEntry{},
		}
		if err := manifest.Save(dir, m); err != nil {
			t.Fatalf("cannot save manifest: %v", err)
		}
		if _, err := manifest.Load(dir); err == nil {
			t.Fatalf("extends %q on schemaVersion 1 must be refused, got a clean load", extends)
		} else if !strings.Contains(err.Error(), "schemaVersion 2") {
			t.Fatalf("extends %q: the refusal must name the schema requirement, got %v", extends, err)
		}
	})
}

func isSelfOrStrictAncestor(parent, child string) bool {
	p, err := filepath.Abs(parent)
	if err != nil {
		return false
	}
	c, err := filepath.Abs(child)
	if err != nil {
		return false
	}
	p, c = filepath.Clean(p), filepath.Clean(c)
	return p == c || strings.HasPrefix(c, p+string(filepath.Separator))
}

func chainContains(chain []string, dir string) bool {
	for _, d := range chain {
		if d == dir {
			return true
		}
	}
	return false
}

func excludeSeen(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
