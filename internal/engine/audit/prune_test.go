package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pruneTestTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"tests/a.spec.ts": "// qakit-waiver: owner=@alice expires=2020-01-01 reason=\"old\"\ntest.skip('x', () => {})\n",
		"tests/b.spec.ts": "// qakit-waiver: owner=@bob expires=2999-12-31 reason=\"still valid\"\ntest.skip('y', () => {})\n",
		"tests/c.spec.ts": "test.skip('z', () => {}) // qakit-waiver: owner=@eve expires=2020-01-01 reason=\"inline\"\n",
		"src/util.py":     "# qakit-waiver: owner=@max expires=2020-06-15 reason=\"py\"\nimport os\n",
		"README.md":       "not code, no waiver here\n",
	}
	for rel, content := range files {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestPruneExpiredWaivers(t *testing.T) {
	dir := pruneTestTree(t)

	res, err := PruneExpiredWaivers(dir, nil, false)
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if res.Pruned != 2 {
		t.Fatalf("expected 2 pruned standalone waivers, got %d (%+v)", res.Pruned, res)
	}
	if res.Inline != 1 {
		t.Fatalf("expected 1 inline (trailing) expired waiver left untouched, got %d", res.Inline)
	}
	if len(res.FilesChanged) != 2 {
		t.Fatalf("expected 2 changed files, got %v", res.FilesChanged)
	}

	a, err := os.ReadFile(filepath.Join(dir, "tests/a.spec.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(a), "qakit-waiver") {
		t.Fatalf("expired waiver must be removed:\n%s", a)
	}
	if !strings.Contains(string(a), "test.skip('x'") {
		t.Fatalf("the code line must stay:\n%s", a)
	}

	b, err := os.ReadFile(filepath.Join(dir, "tests/b.spec.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "expires=2999-12-31") {
		t.Fatalf("a valid waiver must be kept:\n%s", b)
	}

	c, err := os.ReadFile(filepath.Join(dir, "tests/c.spec.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(c), "qakit-waiver") {
		t.Fatalf("a trailing waiver on a code line must be left untouched:\n%s", c)
	}

	// A second prune is a no-op.
	again, err := PruneExpiredWaivers(dir, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if again.Pruned != 0 || len(again.FilesChanged) != 0 {
		t.Fatalf("second prune must be a no-op: %+v", again)
	}
}

func TestPruneExpiredWaiversDryRun(t *testing.T) {
	dir := pruneTestTree(t)

	res, err := PruneExpiredWaivers(dir, nil, true)
	if err != nil {
		t.Fatalf("dry-run prune: %v", err)
	}
	if !res.DryRun || res.Pruned != 2 {
		t.Fatalf("dry-run should report 2 prunable, got %+v", res)
	}
	a, err := os.ReadFile(filepath.Join(dir, "tests/a.spec.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(a), "qakit-waiver") {
		t.Fatalf("dry-run must not write:\n%s", a)
	}
}

func TestPruneExpiredWaiversRespectsExclude(t *testing.T) {
	dir := pruneTestTree(t)

	res, err := PruneExpiredWaivers(dir, []string{"tests"}, true)
	if err != nil {
		t.Fatal(err)
	}
	// Only src/util.py is scanned then.
	if res.Pruned != 1 || len(res.FilesChanged) != 1 || res.FilesChanged[0] != "src/util.py" {
		t.Fatalf("exclude=tests should leave only the python waiver, got %+v", res)
	}
}

func TestWaiverExpired(t *testing.T) {
	today := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		expires string
		want    bool
	}{
		{"2020-01-01", true},
		{"2026-01-15", false}, // expires today: still valid
		{"2999-12-31", false},
		{"", false},           // invalid, not expired
		{"not-a-date", false}, // invalid, not expired
	}
	for _, c := range cases {
		w := &Waiver{Expires: c.expires}
		if got := waiverExpired(w, today); got != c.want {
			t.Errorf("waiverExpired(expires=%q) = %v, want %v", c.expires, got, c.want)
		}
	}
}
