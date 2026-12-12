package engine

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// CP-05: hasTSBin recognizes TypeScript entry points in every bin shape.
func TestHasTSBin(t *testing.T) {
	tests := []struct {
		name string
		bin  string
		want bool
	}{
		{name: "absent", bin: "", want: false},
		{name: "json null", bin: "null", want: false},
		{name: "string ts", bin: `"./src/bin.ts"`, want: true},
		{name: "string js", bin: `"./dist/bin.js"`, want: false},
		{name: "map with ts target", bin: `{"tool":"./dist/a.js","dev":"./src/b.ts"}`, want: true},
		{name: "map without ts target", bin: `{"tool":"./dist/a.js"}`, want: false},
		{name: "unsupported array", bin: `["./src/bin.ts"]`, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := packageJSON{}
			if tt.bin != "" {
				p.Bin = json.RawMessage(tt.bin)
			}
			if got := p.hasTSBin(); got != tt.want {
				t.Fatalf("hasTSBin(%s) = %v, want %v", tt.bin, got, tt.want)
			}
		})
	}
}

// CP-06: a package.json bin map pointing at .ts proposes qa-tooling even when
// src/bin.ts does not exist on disk.
func TestDetectStackTSBinFromPackageJSON(t *testing.T) {
	dir := t.TempDir()
	writeStackFile(t, dir, "package.json", `{"bin":{"tool":"./src/cli.ts"}}`)

	det := DetectStack(dir)
	if det.Preset != "qa-tooling" {
		t.Fatalf("Preset = %q, want qa-tooling (det=%+v)", det.Preset, det)
	}
	found := false
	for _, s := range det.Signals {
		if s == "TypeScript bin entry point" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Signals = %v, want %q", det.Signals, "TypeScript bin entry point")
	}
}

// CP-11: the thin engine facades delegate to their subpackages.
func TestEngineFacadesDelegate(t *testing.T) {
	t.Run("IsRemoteOverlaySource", func(t *testing.T) {
		if !IsRemoteOverlaySource("https://example.com/team/overlay.git") {
			t.Fatalf("expected https git URL to be remote")
		}
		if IsRemoteOverlaySource("./local-overlay") {
			t.Fatalf("expected local path not to be remote")
		}
	})

	res := VerifyResult{
		Dir:             "/repo",
		Preset:          "ai-overlay",
		Rounds:          1,
		ConfiguredGates: []string{"vet"},
		Gates:           []GateRun{{Gate: "vet", Command: []string{"go", "vet"}, Round: 1}},
		Passed:          true,
	}

	t.Run("WriteJUnit", func(t *testing.T) {
		var buf bytes.Buffer
		if err := WriteJUnit(&buf, res); err != nil {
			t.Fatalf("WriteJUnit: %v", err)
		}
		if !strings.Contains(buf.String(), "<testsuite") {
			t.Fatalf("JUnit output lacks <testsuite:\n%s", buf.String())
		}
	})

	t.Run("WriteSARIF", func(t *testing.T) {
		var buf bytes.Buffer
		if err := WriteSARIF(&buf, res, "test"); err != nil {
			t.Fatalf("WriteSARIF: %v", err)
		}
		var doc struct {
			Runs []json.RawMessage `json:"runs"`
		}
		if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
			t.Fatalf("SARIF is not JSON: %v\n%s", err, buf.String())
		}
		if len(doc.Runs) == 0 {
			t.Fatalf("SARIF has no runs:\n%s", buf.String())
		}
	})

	t.Run("Audit", func(t *testing.T) {
		got, err := Audit(AuditOptions{Dir: t.TempDir()})
		if err != nil {
			t.Fatalf("Audit: %v", err)
		}
		if !got.Passed {
			t.Fatalf("expected empty dir to pass audit, got %+v", got)
		}
	})

	t.Run("Verify", func(t *testing.T) {
		dir := t.TempDir()
		// The test binary with a pattern that matches nothing exits 0 quickly.
		if err := manifest.Save(dir, manifest.Manifest{
			SchemaVersion: manifest.SchemaVersion,
			Preset:        "ai-overlay",
			Adapters:      []string{"agy"},
			Verify: &manifest.VerifyConfig{Gates: []manifest.VerifyGate{
				{Name: "noop", Command: []string{os.Args[0], "-test.run=^$"}},
			}},
			Files: map[string]manifest.FileEntry{},
		}); err != nil {
			t.Fatalf("save manifest: %v", err)
		}
		got, err := Verify(VerifyOptions{Dir: dir})
		if err != nil {
			t.Fatalf("Verify: %v", err)
		}
		if !got.Passed || len(got.Gates) != got.Rounds || got.Gates[0].Gate != "noop" {
			t.Fatalf("expected noop gate to pass every round, got %+v", got)
		}
	})
}
