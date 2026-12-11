package engine

import (
	"sync"
	"testing"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/manifest"
)

// Concurrent workflows on the same directory (the MCP server dispatches tool
// calls concurrently) must serialize on the per-directory mutex: parallel
// adds of different modules must all land in .qakit.json, none lost.
func TestConcurrentAddsSerializePerDirectory(t *testing.T) {
	modules := assets.AvailableModules()
	if len(modules) < 4 {
		t.Fatalf("need at least 4 modules for this test, got %v", modules)
	}
	dir := t.TempDir()
	if _, err := Init(InitOptions{Dir: dir, Preset: "ai-overlay", Adapters: []string{"agy"}, QakitVersion: "0.6.2"}); err != nil {
		t.Fatalf("init: %v", err)
	}

	pick := modules[:4]
	var wg sync.WaitGroup
	errs := make(chan error, len(pick))
	for _, m := range pick {
		wg.Add(1)
		go func(mod string) {
			defer wg.Done()
			_, err := Add(AddOptions{Dir: dir, Modules: []string{mod}, QakitVersion: "0.6.2"})
			errs <- err
		}(m)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent add failed: %v", err)
		}
	}

	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	have := map[string]bool{}
	for _, mod := range m.Modules {
		have[mod] = true
	}
	for _, mod := range pick {
		if !have[mod] {
			t.Fatalf("module %q lost by a concurrent add; manifest modules: %v", mod, m.Modules)
		}
	}
}
