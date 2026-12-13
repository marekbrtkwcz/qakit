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
