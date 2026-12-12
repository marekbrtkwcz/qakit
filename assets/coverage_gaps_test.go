package assets

import (
	"reflect"
	"testing"
)

// CP-10: mergeLayer populates skills/files from a preset layer and marks files
// under managed/ as managed.
func TestMergeLayerPresetAndManagedRoots(t *testing.T) {
	skills := map[string]Skill{}
	agents := map[string]Agent{}
	files := map[string]TemplateFile{}

	if err := mergeLayer("presets/web-e2e", skills, agents, files); err != nil {
		t.Fatalf("mergeLayer(web-e2e): %v", err)
	}
	if _, ok := skills["qa-web-e2e"]; !ok {
		t.Fatalf("expected qa-web-e2e skill, got %v", mapKeys(skills))
	}
	if len(files) == 0 {
		t.Fatalf("expected web-e2e files/ to be merged")
	}
	for p, f := range files {
		if f.Managed {
			t.Fatalf("file %s from files/ must not be managed", p)
		}
	}

	managed := map[string]TemplateFile{}
	if err := mergeLayer("modules/git-hooks", map[string]Skill{}, map[string]Agent{}, managed); err != nil {
		t.Fatalf("mergeLayer(git-hooks): %v", err)
	}
	if len(managed) == 0 {
		t.Fatalf("expected git-hooks managed/ files to be merged")
	}
	for p, f := range managed {
		if !f.Managed {
			t.Fatalf("file %s from managed/ must be managed", p)
		}
	}

	// A root without any layer directories is a no-op, not an error.
	empty := map[string]TemplateFile{}
	if err := mergeLayer("presets/ai-overlay", map[string]Skill{}, map[string]Agent{}, empty); err != nil {
		t.Fatalf("mergeLayer(ai-overlay): %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("expected no files from ai-overlay layer, got %d", len(empty))
	}
}

// SD-01: module names are normalized and deduplicated before being applied.
func TestLoadBundleNormalizesAndDedupsModules(t *testing.T) {
	b, err := LoadBundle("ai-overlay", "+Bug-Triage", "bug-triage", " ")
	if err != nil {
		t.Fatalf("LoadBundle: %v", err)
	}
	if !reflect.DeepEqual(b.Modules, []string{"bug-triage"}) {
		t.Fatalf("Modules = %v, want [bug-triage]", b.Modules)
	}
}

func mapKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
