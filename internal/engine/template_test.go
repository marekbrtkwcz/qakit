package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/engine"
)

func TestInitGoAPISubstitutesGoModuleAndAddReusesIt(t *testing.T) {
	dir := t.TempDir()

	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "go-api",
		Adapters: []string{"agy"},
		GoModule: "github.com/acme/orders-api",
	}); err != nil {
		t.Fatalf("Init go-api failed: %v", err)
	}

	goMod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	if !strings.Contains(string(goMod), "module github.com/acme/orders-api") {
		t.Fatalf("expected custom module in go.mod, got:\n%s", string(goMod))
	}

	handlerTest, err := os.ReadFile(filepath.Join(dir, "internal", "api", "handler_test.go"))
	if err != nil {
		t.Fatalf("read handler_test.go: %v", err)
	}
	if !strings.Contains(string(handlerTest), `"github.com/acme/orders-api/internal/api"`) {
		t.Fatalf("expected custom module import in handler_test.go, got:\n%s", string(handlerTest))
	}

	// Attaching security-reg later must read the module path from existing go.mod.
	if _, err := engine.Add(engine.AddOptions{
		Dir:     dir,
		Modules: []string{"security-reg"},
	}); err != nil {
		t.Fatalf("Add security-reg failed: %v", err)
	}

	secTest, err := os.ReadFile(filepath.Join(dir, "internal", "api", "security_regression_test.go"))
	if err != nil {
		t.Fatalf("read security_regression_test.go: %v", err)
	}
	if !strings.Contains(string(secTest), `"github.com/acme/orders-api/internal/api"`) {
		t.Fatalf("expected security_regression_test.go to reuse go.mod module path, got:\n%s", string(secTest))
	}
}

func TestInitWebE2ESubstitutesProjectNameFromDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "My Checkout App")
	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "web-e2e",
		Adapters: []string{"agy"},
	}); err != nil {
		t.Fatalf("Init web-e2e failed: %v", err)
	}

	pkg, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		t.Fatalf("read package.json: %v", err)
	}
	if !strings.Contains(string(pkg), `"name": "my-checkout-app"`) {
		t.Fatalf("expected sanitized dir name in package.json, got:\n%s", string(pkg))
	}
}

func TestSyncAddRemovePropagateOverlayWarnings(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# Custom without reference\n"), 0o644); err != nil {
		t.Fatalf("seed CLAUDE.md: %v", err)
	}

	if _, err := engine.Init(engine.InitOptions{
		Dir:      dir,
		Preset:   "ai-overlay",
		Adapters: []string{"claude"},
	}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	syncRes, err := engine.Sync(engine.SyncOptions{Dir: dir})
	if err != nil || len(syncRes.Warnings) != 1 {
		t.Fatalf("expected 1 warning from Sync, got err=%v warnings=%v", err, syncRes.Warnings)
	}

	addRes, err := engine.Add(engine.AddOptions{Dir: dir, Modules: []string{"ci-pipeline"}})
	if err != nil || len(addRes.Warnings) != 1 {
		t.Fatalf("expected 1 warning from Add, got err=%v warnings=%v", err, addRes.Warnings)
	}

	rmRes, err := engine.Remove(engine.RemoveOptions{Dir: dir, Modules: []string{"ci-pipeline"}})
	if err != nil || len(rmRes.Warnings) != 1 {
		t.Fatalf("expected 1 warning from Remove, got err=%v warnings=%v", err, rmRes.Warnings)
	}
}
