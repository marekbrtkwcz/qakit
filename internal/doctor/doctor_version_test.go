package doctor

import (
	"errors"
	"strings"
	"testing"
)

func TestNodeVersionProbeEnforcesMinimum(t *testing.T) {
	origProbe := probeVersion
	t.Cleanup(func() { probeVersion = origProbe })

	lookup := func(bin string) (string, error) {
		if bin == "node" {
			return "/usr/local/bin/node", nil
		}
		return "", errors.New("not found")
	}

	// 1. Found but older than the required 23.6 -> VersionOK=false with an upgrade hint.
	probeVersion = func(binary, flag string) string {
		if binary != "node" || flag != "--version" {
			t.Fatalf("unexpected probe call: %s %s", binary, flag)
		}
		return "22.1.0"
	}
	res, err := Run([]string{"node"}, "linux", lookup)
	if err != nil {
		t.Fatalf("Run(node) failed: %v", err)
	}
	if len(res) != 1 || !res[0].Found || res[0].VersionOK || res[0].Version != "22.1.0" {
		t.Fatalf("expected old node to be found but not OK, got %+v", res[0])
	}
	if !strings.Contains(res[0].InstallHint, "23.6+") {
		t.Fatalf("expected upgrade hint mentioning 23.6+, got %q", res[0].InstallHint)
	}
	if res[0].Satisfied() {
		t.Fatal("old node must not satisfy required checks")
	}

	// 2. New enough -> VersionOK=true.
	probeVersion = func(string, string) string { return "24.5.0" }
	res, err = Run([]string{"node"}, "linux", lookup)
	if err != nil {
		t.Fatalf("Run(node) failed: %v", err)
	}
	if len(res) != 1 || !res[0].Found || !res[0].VersionOK || res[0].Version != "24.5.0" {
		t.Fatalf("expected current node to be OK, got %+v", res[0])
	}

	// 3. Probe failure (empty version) -> VersionOK stays true, version empty.
	probeVersion = func(string, string) string { return "" }
	res, err = Run([]string{"node"}, "linux", lookup)
	if err != nil {
		t.Fatalf("Run(node) failed: %v", err)
	}
	if len(res) != 1 || !res[0].VersionOK || res[0].Version != "" {
		t.Fatalf("expected probe failure to stay informational, got %+v", res[0])
	}
}
