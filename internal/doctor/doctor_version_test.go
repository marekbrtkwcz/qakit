package doctor

import (
	"errors"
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
