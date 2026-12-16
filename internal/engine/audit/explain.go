package audit

import (
	"fmt"
	"strings"
)

// RuleExplanation documents one audit rule: why it exists, how to fix it,
// concrete before/after examples, and valid waiver/opt-in syntax.
type RuleExplanation struct {
	Rule          Rule   `json:"rule"`
	Summary       string `json:"summary"`
	Why           string `json:"why"`
	Fix           string `json:"fix"`
	BadExample    string `json:"badExample"`
	GoodExample   string `json:"goodExample"`
	WaiverExample string `json:"waiverExample,omitempty"`
	OptInExample  string `json:"optInExample,omitempty"`
}

var ruleExplanations = map[Rule]RuleExplanation{
	RuleSkipTest: {
		Rule:          RuleSkipTest,
		Summary:       ruleDescriptions[RuleSkipTest],
		Why:           "Skipped or focused tests (`test.skip`, `it.only`, `t.Skip`, `@pytest.mark.skip`) silently turn red builds green and accumulate forgotten coverage holes.",
		Fix:           "Re-enable the test and fix the root cause (or stabilize flakiness). If the test only runs against an optional external service, gate it with `qakit-optin: env=...`.",
		BadExample:    `test.skip("checkout flow", async () => { ... });`,
		GoodExample:   `test("checkout flow", async () => { ... });`,
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="waiting for upstream #123"`,
		OptInExample:  `// qakit-optin: env=API_BASE_URL,API_TOKEN reason="live staging probe"`,
	},
	RuleSuppressLint: {
		Rule:          RuleSuppressLint,
		Summary:       ruleDescriptions[RuleSuppressLint],
		Why:           "Inline lint suppressions (`//nolint`, `eslint-disable`, `biome-ignore`, `# noqa`, `# pylint: disable`) hide real bugs and static-analysis findings without review.",
		Fix:           "Fix the underlying lint violation instead of silencing the rule. Only add a time-bounded `qakit-waiver:` when the linter has a verified false positive.",
		BadExample:    `_ = conn.Close() //nolint:errcheck`,
		GoodExample:   `if err := conn.Close(); err != nil { return err }`,
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="close error logged via deferred wrapper"`,
	},
	RuleSuppressType: {
		Rule:          RuleSuppressType,
		Summary:       ruleDescriptions[RuleSuppressType],
		Why:           "Type suppressions (`@ts-ignore`, `@ts-expect-error`, `# pyright: ignore`, `# mypy: ignore-errors`) bypass compile-time contracts and mask runtime crashes.",
		Fix:           "Narrow or fix the type signature (or validate external input with Zod/Pydantic) instead of silencing the type checker.",
		BadExample:    `// @ts-ignore\nconst id = payload.user.id;`,
		GoodExample:   `const parsed = UserPayloadSchema.parse(payload);\nconst id = parsed.user.id;`,
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="third-party .d.ts missing overload"`,
	},
	RuleCIContinueOnError: {
		Rule:          RuleCIContinueOnError,
		Summary:       ruleDescriptions[RuleCIContinueOnError],
		Why:           "`continue-on-error: true` in GitHub Actions lets failing lint, security, or test jobs report a green check mark on pull requests.",
		Fix:           "Remove `continue-on-error: true` and fix the failing step so CI remains an honest gate.",
		BadExample:    "- name: Tests\n  continue-on-error: true\n  run: npm test",
		GoodExample:   "- name: Tests\n  run: npm test",
		WaiverExample: `# qakit-waiver: owner=@alice expires=2026-12-31 reason="advisory job during rollout"`,
	},
	RuleTautologyAssert: {
		Rule:          RuleTautologyAssert,
		Summary:       ruleDescriptions[RuleTautologyAssert],
		Why:           "Tautological assertions (`expect(true).toBe(true)`, `assert True`, `assert.ok(true)`) pass even when the code under test is completely broken.",
		Fix:           "Assert a real business outcome, state transition, or returned value produced by the unit under test.",
		BadExample:    `expect(true).toBe(true);`,
		GoodExample:   `expect(order.status).toBe("confirmed");`,
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="temporary placeholder during migration"`,
	},
	RuleEmptyCatch: {
		Rule:          RuleEmptyCatch,
		Summary:       ruleDescriptions[RuleEmptyCatch],
		Why:           "An empty `catch {}` or `except ...: pass` in a test silently swallows unexpected exceptions, turning failures into false passes.",
		Fix:           "Let unexpected errors fail the test, or assert the exact expected error type/message (e.g., `expect(...).rejects.toThrow(...)` or `pytest.raises(...)`).",
		BadExample:    `try { await submit(); } catch (e) {}`,
		GoodExample:   `await expect(submit()).rejects.toThrow(/validation failed/);`,
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="best-effort teardown cleanup"`,
	},
	RuleEmptyTest: {
		Rule:          RuleEmptyTest,
		Summary:       ruleDescriptions[RuleEmptyTest],
		Why:           "An empty test body (`test('...', () => {})`, `def test_x(): pass`) inflates test counts and looks green while verifying zero behavior.",
		Fix:           "Implement concrete assertions covering the scenario, or delete the stub test if the scenario is no longer needed.",
		BadExample:    `test("creates invoice", () => {});`,
		GoodExample:   `test("creates invoice", async () => { const inv = await createInvoice(cart); expect(inv.total).toBe(4200); });`,
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="pending endpoint implementation"`,
	},
	RuleRunnerWeakening: {
		Rule:          RuleRunnerWeakening,
		Summary:       ruleDescriptions[RuleRunnerWeakening],
		Why:           "Flags like `--passWithNoTests`, `pytest -k 'not ...'`, or `--deselect` in runner configs/CI silently drop tests or let an empty test suite pass.",
		Fix:           "Remove the weakening flag from configuration/CI so missing or failing tests fail the build loudly.",
		BadExample:    `"test": "vitest run --passWithNoTests"`,
		GoodExample:   `"test": "vitest run"`,
		WaiverExample: `# qakit-waiver: owner=@alice expires=2026-12-31 reason="scoped matrix shard"`,
	},
	RuleRatchetRegression: {
		Rule:        RuleRatchetRegression,
		Summary:     ruleDescriptions[RuleRatchetRegression],
		Why:         "`qakit audit --ratchet` enforces that coverage thresholds (`fail_under`, `coverageThreshold`/`thresholds`), baseline debt, and active waivers only improve and never regress.",
		Fix:         "Restore the lowered threshold (or add tests to meet it), remove newly added baseline entries, or resolve waivers instead of adding new ones.",
		BadExample:  `fail_under = 60  # lowered from 85`,
		GoodExample: `fail_under = 85  # kept or raised`,
	},
	RuleHardSleep: {
		Rule:          RuleHardSleep,
		Summary:       ruleDescriptions[RuleHardSleep],
		Why:           "Fixed sleeps (`page.waitForTimeout`, `driver.pause`/`browser.pause`, `time.sleep`, `time.Sleep`, `new Promise(r => setTimeout(r, ...))`, `cy.wait(5000)`) create timing races: too short and the test flakes under CI load; too long and the suite slows to a crawl.",
		Fix:           "Await an explicit condition: Playwright web-first assertions (`await expect(locator).toBeVisible()`), WebdriverIO `waitForDisplayed`/`waitForExist`, network/DOM events, channels/contexts in Go, or fake timers (`vi.useFakeTimers`, `page.clock`).",
		BadExample:    `await page.waitForTimeout(2000);`,
		GoodExample:   `await expect(page.getByRole("status")).toHaveText("Saved");`,
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="helper subprocess blocks to test timeout cancellation"`,
	},
	RuleForcedAction: {
		Rule:          RuleForcedAction,
		Summary:       ruleDescriptions[RuleForcedAction],
		Why:           "Passing `force: true` (or `force=True` in Python Playwright) skips visibility, stability, and hit-target checks, hiding real UI bugs such as covered buttons, disabled controls, or broken overlays.",
		Fix:           "Wait for the element to become actionable (dismiss blocking overlays, wait for animations/loading spinners to settle) and perform a normal user interaction.",
		BadExample:    `await page.getByRole("button", { name: "Pay" }).click({ force: true });`,
		GoodExample:   `await expect(page.getByTestId("spinner")).toBeHidden();\nawait page.getByRole("button", { name: "Pay" }).click();`,
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="custom styled range input obscured by label overlay"`,
	},
	RuleFragileSelector: {
		Rule:          RuleFragileSelector,
		Summary:       ruleDescriptions[RuleFragileSelector],
		Why:           "Positional indexes (`.nth(N)`) and raw XPath (`locator(\"xpath=...\")`, `locator(\"//div[3]/...\")`, WebdriverIO `$(\"//...\")`/`$$(\"//...\")`) couple tests to incidental DOM layout so harmless markup changes break the suite.",
		Fix:           "Use resilient, user-facing locators (`getByRole`, `getByLabel`, `getByText`, `getByTestId`) or filter by accessible content (`filter({ hasText: ... })`); in WebdriverIO prefer accessibility ids (`~id`) or test tags.",
		BadExample:    `await page.locator("xpath=//div[3]/button").click();\nawait page.locator(".row").nth(2).click();`,
		GoodExample:   `await page.getByRole("row", { name: /Invoice #42/ }).getByRole("button", { name: "Open" }).click();`,
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="third-party widget lacks accessible roles"`,
	},
	RuleDebugLeftover: {
		Rule:          RuleDebugLeftover,
		Summary:       ruleDescriptions[RuleDebugLeftover],
		Why:           "Interactive debug statements (`page.pause()`, `debugger;`, `breakpoint()`, `pdb.set_trace()`) hang headless CI runs until timeout or leak into production code.",
		Fix:           "Remove the debug statement before committing; use Playwright trace viewer (`--trace on`) or test logs for CI diagnostics.",
		BadExample:    `await page.pause();`,
		GoodExample:   `await expect(page.getByRole("heading", { name: "Dashboard" })).toBeVisible();`,
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="interactive debug helper guarded by CLI flag"`,
	},
	RuleInsecureClient: {
		Rule:          RuleInsecureClient,
		Summary:       ruleDescriptions[RuleInsecureClient],
		Why:           "Disabling TLS verification (`verify=False`, `InsecureSkipVerify: true`, `ignoreHTTPSErrors: true`, `rejectUnauthorized: false`) silently masks certificate errors and invites copy-paste into production code.",
		Fix:           "Trust the test CA explicitly (e.g. `httptest.NewTLSServer` client, `SSL_CERT_FILE`, or a scoped test CA bundle) instead of disabling certificate verification.",
		BadExample:    `resp = httpx.get(url, verify=False)`,
		GoodExample:   `resp = httpx.get(url, verify=test_ca_bundle)`,
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="ephemeral self-signed staging cert without CA bundle"`,
	},
	RuleHardcodedSecret: {
		Rule:          RuleHardcodedSecret,
		Summary:       ruleDescriptions[RuleHardcodedSecret],
		Why:           "Hardcoded JWT bearer tokens, API keys (`AKIA...`, `ghp_...`, `sk-proj-...`, `glpat-...`), or private keys committed in test files leak credentials into git history and CI logs.",
		Fix:           "Load credentials from environment variables (`process.env`, `os.Getenv`, `os.environ`) or mint ephemeral synthetic tokens inside test fixtures.",
		BadExample:    `const headers = { Authorization: "Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.sig" };`,
		GoodExample:   `const headers = { Authorization: "Bearer " + process.env.API_TEST_TOKEN };`,
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="synthetic key fixture for secret-scanner regression test"`,
	},
	RuleProdURLInTest: {
		Rule:          RuleProdURLInTest,
		Summary:       ruleDescriptions[RuleProdURLInTest],
		Why:           "Hardcoding production hostnames (`https://prod...`, `https://api.production...`) in test code risks running mutating or load tests against live customer environments.",
		Fix:           "Read the target URL from environment config (`BASE_URL` / `.env.example`) and use RFC 2606 domains (`*.example.test`) or `localhost` for fixtures.",
		BadExample:    `await page.goto("https://prod.acme.io/checkout");`,
		GoodExample:   `await page.goto(env.BASE_URL + "/checkout");`,
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="read-only synthetic uptime check against public status page"`,
	},
	RuleDuplicateTest: {
		Rule:          RuleDuplicateTest,
		Summary:       ruleDescriptions[RuleDuplicateTest],
		Why:           "The same test name in two files makes reports and `-t`/grep selection ambiguous: runners match by name, so one copy can silently shadow the other and a red run points at the wrong file.",
		Fix:           "Rename one of the tests so every name is unique across the repository (include the module or scenario, e.g. \"login page rejects wrong password\" vs \"api login returns 401\").",
		BadExample:    "tests/a/login.spec.ts and tests/b/login.spec.ts both declare test(\"login works\", ...)",
		GoodExample:   "test(\"login page shows error on wrong password\", ...) and test(\"POST /login returns 401 on wrong password\", ...)",
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="legacy suite merge in progress, tracked in #456"`,
	},
	RuleMissingTimeout: {
		Rule:          RuleMissingTimeout,
		Summary:       ruleDescriptions[RuleMissingTimeout],
		Why:           "A Playwright spec without any timeout (not in the file, not in playwright.config) hangs until the global runner default, which stalls CI and hides flaky slow tests.",
		Fix:           "Set an explicit per-suite timeout with `test.setTimeout(...)` or a file-level `test.use({ timeout: ... })`; set a project default `timeout:` in playwright.config.ts to cover all specs.",
		BadExample:    "test(\"checkout\", async ({ page }) => { /* no setTimeout, no config timeout */ });",
		GoodExample:   "test.describe(\"checkout\", () => { test.setTimeout(30_000); ... });",
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="long-running soak spec covered by the CI job timeout"`,
	},
	RuleAssertionFreeTest: {
		Rule:          RuleAssertionFreeTest,
		Summary:       ruleDescriptions[RuleAssertionFreeTest],
		Why:           "A test whose body contains no assertion (`test(...)` with only a `page.goto`, `def test_x` with only a call, `func TestX` without `t.Error`) always passes — even when the code under test is completely broken. Splitting the body across lines dodges the single-line empty-test rule, so this rule scans the whole block.",
		Fix:           "Assert a real observable outcome inside the test body (response status/body, UI state, side effect, returned value).",
		BadExample:    "test(\"login\", async ({ page }) => {\n  await page.goto(\"/login\");\n  await page.click(\"button\");\n});",
		GoodExample:   "test(\"login\", async ({ page }) => {\n  await page.goto(\"/login\");\n  await page.click(\"button\");\n  await expect(page).toHaveURL(/\\/dashboard/);\n});",
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="smoke stub until the endpoint ships"`,
	},
	RuleWeakOnlyAssert: {
		Rule:          RuleWeakOnlyAssert,
		Summary:       ruleDescriptions[RuleWeakOnlyAssert],
		Why:           "Assertions like `expect(x).toBeDefined()`, `expect(x).toBeTruthy()`, `assert res is not None`, or a bare `t.Fail()` pass for almost any non-crashing behavior — the test looks green while verifying nothing meaningful.",
		Fix:           "Assert the concrete expected value or state (toBe/toEqual on the real payload, assertEqual on fields, t.Fatalf with a message on the failure branch).",
		BadExample:    "test(\"creates invoice\", () => {\n  expect(createInvoice(cart)).toBeDefined();\n});",
		GoodExample:   "test(\"creates invoice\", () => {\n  expect(createInvoice(cart).total).toBe(4200);\n});",
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="interim smoke check during migration"`,
	},
	RuleSwallowedError: {
		Rule:          RuleSwallowedError,
		Summary:       ruleDescriptions[RuleSwallowedError],
		Why:           "A multi-line `catch { return }` / `except ...: return` discards the error entirely: the failure path looks like a success path, and the test stays green while the operation failed. Single-line empty catches are caught by empty-catch; this rule catches the split-across-lines variant.",
		Fix:           "Assert the expected error (`expect(...).rejects.toThrow(...)`, `pytest.raises(...)`) or at minimum log/record it; never silently return from an error handler in a test.",
		BadExample:    "try {\n  await submit();\n} catch (e) {\n  return;\n}",
		GoodExample:   "await expect(submit()).rejects.toThrow(/validation failed/);",
		WaiverExample: `// qakit-waiver: owner=@alice expires=2026-12-31 reason="best-effort cleanup in teardown"`,
	},
}

// ExplainAllRules returns explanations for every audit rule in canonical order.
func ExplainAllRules() []RuleExplanation {
	out := make([]RuleExplanation, 0, len(allSARIFRules))
	for _, r := range allSARIFRules {
		if exp, ok := ruleExplanations[r]; ok {
			out = append(out, exp)
		}
	}
	return out
}

// ExplainRule returns the detailed explanation for a single audit rule name.
func ExplainRule(name string) (RuleExplanation, error) {
	norm := Rule(strings.ToLower(strings.TrimSpace(name)))
	if exp, ok := ruleExplanations[norm]; ok {
		return exp, nil
	}
	valid := make([]string, 0, len(allSARIFRules))
	for _, r := range allSARIFRules {
		valid = append(valid, string(r))
	}
	return RuleExplanation{}, fmt.Errorf("unknown audit rule %q (known: %s)", name, strings.Join(valid, ", "))
}
