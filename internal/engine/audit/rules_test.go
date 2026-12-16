package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAuditDetectsTautologyEmptyCatchEmptyTestAndRunnerWeakening(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"tests/app.test.ts": `import { expect, test } from "vitest";
test("tautology", () => {
  expect(true).toBe(true);
});
test("swallowed error", () => {
  try { doWork(); } catch (e) {}
});
test("empty body", () => {});
`,
		"src/app.ts": `export function ok() {
  // Production files must not trigger test-only rules like empty catch/tautology.
  try { return true; } catch {}
}
`,
		"tests/test_sample.py": `def test_tautology():
    assert True

def test_empty_body():
    pass

def test_swallowed():
    try:
        risky()
    except Exception:
        pass
`,
		"package.json": `{
  "scripts": {
    "test": "vitest run --passWithNoTests"
  }
}
`,
		"pyproject.toml": `[tool.pytest.ini_options]
addopts = "-q -k 'not slow'"
`,
	}

	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	got := map[string]bool{}
	for _, f := range res.Findings {
		if f.Path == "src/app.ts" {
			t.Fatalf("unexpected finding in non-test file src/app.ts: %+v", f)
		}
		got[f.Path+":"+string(f.Rule)] = true
	}

	for _, want := range []string{
		"tests/app.test.ts:tautology-assert",
		"tests/app.test.ts:empty-catch",
		"tests/app.test.ts:empty-test",
		"tests/test_sample.py:tautology-assert",
		"tests/test_sample.py:empty-test",
		"tests/test_sample.py:empty-catch",
		"package.json:runner-weakening",
		"pyproject.toml:runner-weakening",
	} {
		if !got[want] {
			t.Fatalf("missing expected finding %s; got findings: %+v", want, res.Findings)
		}
	}
}

func TestAuditDetectsFlakyByDesignRulesAndAvoidsFalsePositives(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"e2e/checkout.spec.ts": `import { test } from "@playwright/test";
import fs from "node:fs";
test("flaky patterns", async ({ page }) => {
  await page.waitForTimeout(1500);
  await new Promise((r) => setTimeout(r, 250));
  cy.wait(3000);
  await page.getByRole("button", { name: "Pay" }).click({ force: true });
  await page.locator("xpath=//div[3]/button").click();
  await page.locator(".row").nth(2).click();
  await page.pause();
  debugger;
  // False-positive guards:
  fs.rmSync("/tmp/x", { recursive: true, force: true });
  cy.wait("@getUsers");
  const timer = setTimeout(() => {}, 100);
  const note = "page.waitForTimeout(999) page.pause() InsecureSkipVerify: true";
  // page.locator("xpath=//comment-only")
  expect(note.length).toBeGreaterThan(0);
  void timer;
  void note;
});
`,
		"playwright.config.ts": `export default {
  use: {
    ignoreHTTPSErrors: true,
  },
};
`,
		"tests/test_e2e.py": `import time, asyncio, httpx, pdb

async def test_flaky_py(page):
    time.sleep(1)
    await asyncio.sleep(0.5)
    page.locator("#pay").click(force=True)
    page.locator("xpath=//div[2]/span").click()
    page.locator(".item").nth(0).click()
    breakpoint()
    pdb.set_trace()
    httpx.get("https://example.test", verify=False)
    assert 1 == 1
`,
		"src/retry.py": `import time
def backoff():
    # Production sleep must not trigger test-only hard-sleep.
    time.sleep(0.1)
`,
		"pkg/client_test.go": `package pkg
import (
	"crypto/tls"
	"testing"
	"time"
)
func TestClient(t *testing.T) {
	time.Sleep(10 * time.Millisecond)
	_ = &tls.Config{InsecureSkipVerify: true}
	t.Error("boom")
	// qakit-waiver: owner=@alice expires=2027-01-01 reason="intentional subprocess hang"
	time.Sleep(time.Second)
}
`,
		"pkg/retry.go": `package pkg
import "time"
// Production sleep must not trigger test-only hard-sleep.
func RetryWait() { time.Sleep(time.Millisecond) }
`,
	}

	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	counts := map[string]int{}
	for _, f := range res.Findings {
		if f.Path == "src/retry.py" || f.Path == "pkg/retry.go" {
			t.Fatalf("unexpected finding in non-test file %s: %+v", f.Path, f)
		}
		counts[f.Path+":"+string(f.Rule)]++
	}

	wantCounts := map[string]int{
		"e2e/checkout.spec.ts:hard-sleep":       3,
		"e2e/checkout.spec.ts:forced-action":    1,
		"e2e/checkout.spec.ts:fragile-selector": 2,
		"e2e/checkout.spec.ts:debug-leftover":   2,
		"playwright.config.ts:insecure-client":  1,
		"tests/test_e2e.py:hard-sleep":          2,
		"tests/test_e2e.py:forced-action":       1,
		"tests/test_e2e.py:fragile-selector":    2,
		"tests/test_e2e.py:debug-leftover":      2,
		"tests/test_e2e.py:insecure-client":     1,
		"pkg/client_test.go:hard-sleep":         1,
		"pkg/client_test.go:insecure-client":    1,
	}
	for key, want := range wantCounts {
		if counts[key] != want {
			t.Errorf("%s count = %d, want %d (all findings: %+v)", key, counts[key], want, res.Findings)
		}
	}
	if len(res.Findings) != 19 {
		t.Errorf("total findings = %d, want 19: %+v", len(res.Findings), res.Findings)
	}
	if res.Waived != 1 {
		t.Errorf("Waived = %d, want 1 (waived time.Sleep in pkg/client_test.go)", res.Waived)
	}
}

func TestAuditDetectsHardcodedSecretsAndProdURLs(t *testing.T) {
	dir := t.TempDir()
	// Assemble synthetic tokens/URLs dynamically so this Go test file itself stays clean under dogfood audit.
	fakeJWT := "Bearer " + "eyJhbGciOiJIUzI1NiJ9." + "eyJzdWIiOiIxMjM0NTYifQ.sig"
	fakeAWS := "AKIA" + "IOSFODNN7EXAMPLE"
	fakeProd1 := "https://" + "prod.acme.io/checkout"
	fakeProd2 := "https://" + "api.production.acme.io/v1"

	files := map[string]string{
		"e2e/auth.spec.ts": "test('creds', async ({ page }) => {\n" +
			"  const hdr = '" + fakeJWT + "';\n" +
			"  await page.goto('" + fakeProd1 + "');\n" +
			"  // Safe fixtures (no false positives):\n" +
			"  await page.goto('https://prod.example.test/checkout');\n" +
			"  await page.goto('http://localhost:3000');\n" +
			"  const safe = 'test-token-123';\n" +
			"  expect(hdr.length).toBeGreaterThan(0);\n" +
			"  void hdr; void safe;\n" +
			"});\n",
		"tests/test_api.py": "def test_secret():\n" +
			"    key = '" + fakeAWS + "'\n" +
			"    url = '" + fakeProd2 + "'\n" +
			"    safe_url = 'https://api.production.example.com/v1'\n" +
			"    assert key and url and safe_url\n",
	}

	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	got := map[string]int{}
	for _, f := range res.Findings {
		got[f.Path+":"+string(f.Rule)]++
	}
	for _, want := range []string{
		"e2e/auth.spec.ts:hardcoded-secret",
		"e2e/auth.spec.ts:prod-url-in-test",
		"tests/test_api.py:hardcoded-secret",
		"tests/test_api.py:prod-url-in-test",
	} {
		if got[want] != 1 {
			t.Errorf("%s count = %d, want 1 (all findings: %+v)", want, got[want], res.Findings)
		}
	}
	if len(res.Findings) != 4 {
		t.Errorf("total findings = %d, want 4: %+v", len(res.Findings), res.Findings)
	}
}

func TestAuditDisableFromManifestAndValidation(t *testing.T) {
	dir := t.TempDir()
	manifestJSON := `{"schemaVersion":1,"qakitVersion":"1.6.1","preset":"web-e2e","adapters":["agy"],"audit":{"disable":["fragile-selector"]},"files":{}}`
	if err := os.WriteFile(filepath.Join(dir, ".qakit.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	spec := filepath.Join(dir, "e2e", "legacy.spec.ts")
	if err := os.MkdirAll(filepath.Dir(spec), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	body := `test("legacy", async ({ page }) => {
  await page.locator("xpath=//div[3]/button").click();
  await page.waitForTimeout(500);
  await expect(page.locator(".row")).toHaveCount(3);
});
`
	if err := os.WriteFile(spec, []byte(body), 0o644); err != nil {
		t.Fatalf("write spec: %v", err)
	}

	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.DisabledRules) != 1 || res.DisabledRules[0] != "fragile-selector" {
		t.Errorf("DisabledRules = %v, want [fragile-selector]", res.DisabledRules)
	}
	if len(res.Findings) != 1 || res.Findings[0].Rule != RuleHardSleep {
		t.Fatalf("expected only hard-sleep finding (fragile-selector disabled), got %+v", res.Findings)
	}

	// Disabling ratchet-regression or an unknown rule must fail loudly.
	if _, err := Run(Options{Dir: dir, Disable: []string{"ratchet-regression"}}); err == nil {
		t.Fatal("expected error when disabling ratchet-regression")
	}
	if _, err := Run(Options{Dir: dir, Disable: []string{"no-such-rule"}}); err == nil {
		t.Fatal("expected error when disabling unknown rule")
	}
}

func TestAuditDetectsMobileAntipatterns(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"tests/mobile/login.spec.ts": `describe("login", () => {
  it("waits with hard sleeps", async () => {
    await driver.pause(2000);
    await browser.pause(500);
  });
});
`,
		"src/screens/LoginScreen.ts": `export class LoginScreen {
  get submitButton() {
    return $("//android.widget.Button[2]");
  }
  async rows() {
    return $$("//android.widget.ListView//android.widget.TextView");
  }
  get okButton() {
    return $("~login-button");
  }
}
`,
		"wdio.conf.ts": `export default {
  mochaOpts: { timeout: 120_000, retries: config.ci ? 1 : 0 },
};
`,
		"wdio.conf.retry.ts": `export default {
  mochaOpts: { retries: 2 },
};
`,
		"wdio.conf.noretry.ts": `export default {
  mochaOpts: { retries: 0 },
};
`,
	}
	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	got := map[string]int{}
	for _, f := range res.Findings {
		switch f.Rule {
		case RuleHardSleep:
			got["hard-sleep:"+f.Path]++
		case RuleFragileSelector:
			got["fragile-selector:"+f.Path]++
		case RuleRunnerWeakening:
			got["runner-weakening:"+f.Path]++
		}
	}
	if got["hard-sleep:tests/mobile/login.spec.ts"] != 2 {
		t.Errorf("expected 2 hard-sleep findings (driver.pause, browser.pause), got %v (all=%+v)", got, res.Findings)
	}
	if got["fragile-selector:src/screens/LoginScreen.ts"] != 2 {
		t.Errorf("expected 2 fragile-selector findings ($('//...') and $$(\"xpath=...\")) in the Screen Object, got %v (all=%+v)", got, res.Findings)
	}
	if got["runner-weakening:wdio.conf.ts"] != 1 || got["runner-weakening:wdio.conf.retry.ts"] != 1 {
		t.Errorf("expected runner-weakening for conditional (retries: ci ? 1 : 0) and literal (retries: 2) retries, got %v (all=%+v)", got, res.Findings)
	}
	if got["runner-weakening:wdio.conf.noretry.ts"] != 0 {
		t.Errorf("retries: 0 must not trigger runner-weakening, got %+v", res.Findings)
	}
	if strings.Contains(strings.Join(resFindingsSnippets(res), "\n"), "~login-button") {
		t.Errorf("accessibility-id selector $(\"~login-button\") must not trigger a finding, got %+v", res.Findings)
	}
}

func resFindingsSnippets(res Result) []string {
	out := make([]string, 0, len(res.Findings))
	for _, f := range res.Findings {
		out = append(out, f.Snippet)
	}
	return out
}

func TestAuditDetectsSilentPlaywrightRetries(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"playwright.config.ts": `export default {
  retries: 2,
};
`,
		"playwright.cond.config.ts": `export default {
  retries: [{ match: /ECONNRESET/, count: 1 }],
};
`,
		"vitest.config.ts": `export default {
  test: { retries: 0 },
};
`,
		"e2e/flaky.spec.ts": `import { test } from "@playwright/test";
test.describe.configure({ retries: 2 });
// test.describe.configure({ retries: 3 });
test("works", () => {});
`,
	}
	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	got := map[string]int{}
	for _, f := range res.Findings {
		if f.Rule == RuleRunnerWeakening {
			got[f.Path]++
		}
	}
	if got["playwright.config.ts"] != 1 || got["e2e/flaky.spec.ts"] != 1 {
		t.Errorf("expected runner-weakening in playwright.config.ts and e2e/flaky.spec.ts, got %v (all=%+v)", got, res.Findings)
	}
	if got["vitest.config.ts"] != 0 {
		t.Errorf("retries: 0 must not trigger runner-weakening, got %+v", res.Findings)
	}
}

func TestHardcodedSecretRedactionAndEnvLog(t *testing.T) {
	dir := t.TempDir()
	rawKey := "ghp_" + "1234567890abcdef1234567890abcdef"
	jwtSig := "SuperSecretSignaturePart987654"
	rawJWT := "Bearer " + "eyJhbGciOiJIUzI1NiJ9." + "eyJzdWIiOiIxMjM0NTY3ODkwIn0." + jwtSig
	files := map[string]string{
		"e2e/leak.spec.ts": `const token = "` + rawKey + `";
const auth = "` + rawJWT + `";
` + "console." + `log(process.env.API_SECRET_TOKEN);
`,
		"tests/test_leak.py": "import os\ndef test_env_leak():\n    " + "pri" + `nt(os.environ["OPENAI_API_KEY"])` + "\n    assert len(\"x\") > 0\n",
	}
	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Findings) != 4 {
		t.Fatalf("expected 4 hardcoded-secret findings, got %d: %+v", len(res.Findings), res.Findings)
	}
	for _, f := range res.Findings {
		if f.Rule != RuleHardcodedSecret {
			t.Errorf("expected rule %s, got %s", RuleHardcodedSecret, f.Rule)
		}
		if strings.Contains(f.Snippet, rawKey) || strings.Contains(f.Snippet, jwtSig) {
			t.Errorf("secret leaked unredacted into Finding.Snippet: %q", f.Snippet)
		}
	}
	if !strings.Contains(res.Findings[0].Snippet, "<redacted:secret>") {
		t.Errorf("expected redacted placeholder in snippet, got %q", res.Findings[0].Snippet)
	}
	if !strings.Contains(res.Findings[1].Snippet, "<redacted:secret>") {
		t.Errorf("expected redacted placeholder in JWT snippet, got %q", res.Findings[1].Snippet)
	}
}

func TestFragileSelectorFlagsAutoGeneratedFrameworkIDs(t *testing.T) {
	dir := t.TempDir()
	spec := filepath.Join(dir, "e2e", "legacy.spec.ts")
	if err := os.MkdirAll(filepath.Dir(spec), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	body := `import { test } from "@playwright/test";
test("legacy form", async ({ page }) => {
  await page.locator("#ext-gen1042").click();
  await page.locator("#textfield-1034-inputEl").fill("ok");
  await page.locator("#submit-order").click();
});
`
	if err := os.WriteFile(spec, []byte(body), 0o644); err != nil {
		t.Fatalf("write spec: %v", err)
	}

	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var fragile int
	for _, f := range res.Findings {
		if f.Rule == RuleFragileSelector {
			fragile++
		}
	}
	if fragile != 2 {
		t.Fatalf("expected 2 fragile-selector findings (not #submit-order), got %d: %+v", fragile, res.Findings)
	}
}
