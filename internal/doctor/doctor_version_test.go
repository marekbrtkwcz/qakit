package doctor

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

func TestNodeVersionProbeEnforcesMinimum(t *testing.T) {
	lookup := func(bin string) (string, error) {
		if bin == "node" {
			return "/usr/local/bin/node", nil
		}
		return "", errors.New("not found")
	}

	writeManifest := func(t *testing.T, preset string) string {
		t.Helper()
		dir := t.TempDir()
		if err := manifest.Save(dir, manifest.Manifest{
			SchemaVersion: manifest.SchemaVersion,
			Preset:        preset,
			Adapters:      []string{"agy"},
			Files:         map[string]manifest.FileEntry{},
		}); err != nil {
			t.Fatalf("save manifest: %v", err)
		}
		return dir
	}

	// 1. Found but older than the catalog floor (20.19) -> VersionOK=false with an upgrade hint.
	oldNodeProbes := probeFuncs{
		version: func(binary, flag string) string {
			if binary != "node" || flag != "--version" {
				t.Fatalf("unexpected probe call: %s %s", binary, flag)
			}
			return "17.1.0"
		},
	}
	res, err := runWithRequired([]string{"node"}, nil, nil, "linux", lookup, oldNodeProbes)
	if err != nil {
		t.Fatalf("Run(node) failed: %v", err)
	}
	if len(res) != 1 || !res[0].Found || res[0].VersionOK || res[0].Version != "17.1.0" {
		t.Fatalf("expected old node to be found but not OK, got %+v", res[0])
	}
	if !strings.Contains(res[0].InstallHint, "20.19+") {
		t.Fatalf("expected upgrade hint mentioning 20.19+, got %q", res[0].InstallHint)
	}
	if res[0].Satisfied() {
		t.Fatal("old node must not satisfy required checks")
	}

	// 2. New enough for the catalog floor -> VersionOK=true.
	node22Probes := probeFuncs{version: func(string, string) string { return "22.1.0" }}
	res, err = runWithRequired([]string{"node"}, nil, nil, "linux", lookup, node22Probes)
	if err != nil {
		t.Fatalf("Run(node) failed: %v", err)
	}
	if len(res) != 1 || !res[0].Found || !res[0].VersionOK || res[0].Version != "22.1.0" {
		t.Fatalf("expected node 22 to be OK without a preset manifest, got %+v", res[0])
	}

	// 3. api-only requires 23.6+ (native TypeScript test files): 22.1 must fail.
	apiDir := writeManifest(t, "api-only")
	res, _, err = runForDirWithProbes([]string{"node"}, apiDir, "linux", lookup, node22Probes)
	if err != nil {
		t.Fatalf("RunForDir(node, api-only) failed: %v", err)
	}
	if len(res) != 1 || !res[0].Found || res[0].VersionOK {
		t.Fatalf("expected api-only to reject node 22.1, got %+v", res[0])
	}
	if !strings.Contains(res[0].InstallHint, "23.6+") {
		t.Fatalf("expected api-only upgrade hint mentioning 23.6+, got %q", res[0].InstallHint)
	}
	if res[0].Tool.Optional {
		t.Fatal("node must be required for api-only")
	}

	// 4. web-e2e and perf-k6 stay on the 20.19 floor: 22.1 is fine.
	webDir := writeManifest(t, "web-e2e")
	res, _, err = runForDirWithProbes([]string{"node"}, webDir, "linux", lookup, node22Probes)
	if err != nil {
		t.Fatalf("RunForDir(node, web-e2e) failed: %v", err)
	}
	if len(res) != 1 || !res[0].VersionOK || res[0].Tool.MinVersion != "20.19" {
		t.Fatalf("expected web-e2e to accept node 22.1 with the 20.19 floor, got %+v", res[0])
	}

	// 5. Probe failure (empty version) -> VersionOK stays true, version empty.
	emptyProbes := probeFuncs{version: func(string, string) string { return "" }}
	res, err = runWithRequired([]string{"node"}, nil, nil, "linux", lookup, emptyProbes)
	if err != nil {
		t.Fatalf("Run(node) failed: %v", err)
	}
	if len(res) != 1 || !res[0].VersionOK || res[0].Version != "" {
		t.Fatalf("expected probe failure to stay informational, got %+v", res[0])
	}
}

func TestExtractVersionToken(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"v23.6.0\n", "23.6.0"},
		{"Python 3.12.4\n", "3.12.4"},
		{"v20.19.0-rc.1\n", "20.19.0"},
		{"tool build 42 version 2.1.0+abc\n", "2.1.0"},
		{"build 9999 without version\n", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := extractVersionToken(tc.in); got != tc.want {
			t.Errorf("extractVersionToken(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFixRepoIssuesRefusesSymlinksAndFixesCopilot(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("original\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Regular copilot-instructions without AGENTS.md should be fixed.
	ghDir := filepath.Join(dir, ".github")
	if err := os.MkdirAll(ghDir, 0o755); err != nil {
		t.Fatal(err)
	}
	copilotPath := filepath.Join(ghDir, "copilot-instructions.md")
	if err := os.WriteFile(copilotPath, []byte("# Custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Symlinked CLAUDE.md pointing outside the repo must be refused (skip symlink creation on Windows if unprivileged).
	symlinkCreated := false
	if err := os.Symlink(outside, filepath.Join(dir, "CLAUDE.md")); err == nil {
		symlinkCreated = true
	} else if runtime.GOOS != "windows" {
		t.Fatalf("create symlink: %v", err)
	}

	m := &manifest.Manifest{SchemaVersion: manifest.SchemaVersion, Preset: "ai-overlay"}
	fixes := FixRepoIssues(dir, m)

	gotCopilot, err := os.ReadFile(copilotPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotCopilot), "AGENTS.md") {
		t.Fatalf("expected copilot-instructions.md to reference AGENTS.md, got %q", gotCopilot)
	}

	if symlinkCreated {
		gotOutside, err := os.ReadFile(outside)
		if err != nil {
			t.Fatal(err)
		}
		if string(gotOutside) != "original\n" {
			t.Fatalf("FixRepoIssues followed symlink and modified outside file: %q", gotOutside)
		}
		foundRefusal := false
		for _, f := range fixes {
			if f.Action == "claude-md" && !f.Applied && strings.Contains(f.Detail, "symbolic link") {
				foundRefusal = true
			}
		}
		if !foundRefusal {
			t.Fatalf("expected refusal FixResult for symlinked CLAUDE.md, got %+v", fixes)
		}
	}
}
