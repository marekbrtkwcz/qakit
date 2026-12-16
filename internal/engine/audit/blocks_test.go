package audit

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func runAuditOnFiles(t *testing.T, files map[string]string) Result {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Run(Options{Dir: dir, Now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func rulesOf(res Result) map[Rule]int {
	out := map[Rule]int{}
	for _, f := range res.Findings {
		out[f.Rule]++
	}
	return out
}

func TestBlockAssertionFreeTestJS(t *testing.T) {
	res := runAuditOnFiles(t, map[string]string{
		"tests/login.spec.ts": `import { test } from "@playwright/test";
test("login works", async ({ page }) => {
  await page.goto("/login");
  await page.getByRole("button", { name: "Sign in" }).click();
});
test("has assertion", async ({ page }) => {
  await page.goto("/");
  await expect(page).toHaveTitle(/Welcome/);
});
test.describe("group", () => {
  test("nested", async ({ page }) => {
    await expect(page).toHaveURL(/\//);
  });
});
`,
	})
	got := rulesOf(res)
	if got[RuleAssertionFreeTest] != 1 {
		t.Fatalf("want 1 assertion-free-test, got %+v", res.Findings)
	}
	if res.Findings[0].Rule != RuleAssertionFreeTest || res.Findings[0].Line != 2 {
		t.Fatalf("finding must point at the test header line 2, got %+v", res.Findings[0])
	}
}

func TestBlockWeakOnlyAssert(t *testing.T) {
	res := runAuditOnFiles(t, map[string]string{
		"tests/weak.spec.ts": `import { expect, test } from "@playwright/test";
test("weak", async ({ page }) => {
  await page.goto("/");
  expect(page).toBeDefined();
});
test("strong", async ({ page }) => {
  await page.goto("/");
  expect(page).toBeDefined();
  await expect(page).toHaveTitle(/Welcome/);
});
`,
		"tests/test_weak.py": `def test_weak_only():
    res = call()
    assert res is not None

def test_strong():
    res = call()
    assert res.status == 200
`,
		"pkg/weak_test.go": `package pkg

import "testing"

func TestWeak(t *testing.T) {
	f()
	t.Fail()
}

func TestStrong(t *testing.T) {
	if f() != 1 {
		t.Error("bad")
	}
}
`,
	})
	got := rulesOf(res)
	if got[RuleWeakOnlyAssert] != 3 {
		t.Fatalf("want 3 weak-only-assert (js, py, go), got %+v", res.Findings)
	}
	if got[RuleAssertionFreeTest] != 0 {
		t.Fatalf("no assertion-free expected, got %+v", res.Findings)
	}
}

func TestBlockMultilineCatchAndSwallowed(t *testing.T) {
	res := runAuditOnFiles(t, map[string]string{
		"tests/err.spec.ts": `import { expect, test } from "@playwright/test";
test("empty catch multiline", async ({ page }) => {
  try {
    await submit();
  } catch (e) {
  }
  expect(page).toBeTruthy;
});
test("swallowed return", async ({ page }) => {
  try {
    await submit();
  } catch (e) {
    return;
  }
  await expect(page).toHaveTitle(/x/);
});
test("single-line catch already covered", async ({ page }) => {
  try { await submit(); } catch (e) {}
  await expect(page).toHaveTitle(/x/);
});
test("rethrow is fine", async ({ page }) => {
  try {
    await submit();
  } catch (e) {
    throw e;
  }
  await expect(page).toHaveTitle(/x/);
});
`,
		"tests/test_err.py": `def test_swallowed():
    try:
        call()
    except ValueError:
        return
    assert True or True  # not tautology per rules? assert X or X is strong-ish here

def test_pass_except():
    try:
        call()
    except ValueError:
        pass
    assert 1 == 1
`,
	})
	got := rulesOf(res)
	// swallowed-error: js catch{return} + py except:return.
	if got[RuleSwallowedError] != 2 {
		t.Fatalf("want 2 swallowed-error, got %+v", res.Findings)
	}
	// empty-catch: js multi-line (block rule) + js single-line (line rule) + py pass.
	if got[RuleEmptyCatch] != 3 {
		t.Fatalf("want 3 empty-catch, got %+v", res.Findings)
	}
}

func TestBlockAssertionFreeMultilineGo(t *testing.T) {
	res := runAuditOnFiles(t, map[string]string{
		"pkg/foo_test.go": `package pkg

import "testing"

func TestNoAssertions(t *testing.T) {
	t.Parallel()
	doSomething()
}

func TestSkippedOnly(t *testing.T) {
	t.Skip("flaky")
}
`,
	})
	got := rulesOf(res)
	if got[RuleAssertionFreeTest] != 1 || got[RuleSkipTest] != 1 {
		t.Fatalf("want 1 assertion-free + 1 skip (skip-only test must not double-report), got %+v", res.Findings)
	}
}

func TestBlockWaiverCoversNewRules(t *testing.T) {
	res := runAuditOnFiles(t, map[string]string{
		"tests/waived.spec.ts": `import { test } from "@playwright/test";
// qakit-waiver: owner=@alice expires=2027-01-01 reason="stub during migration"
test("stub", async ({ page }) => {
  await page.goto("/");
});
`,
	})
	if len(res.Findings) != 0 {
		t.Fatalf("waiver must suppress the finding, got findings=%+v", res.Findings)
	}
	covered := false
	for _, w := range res.Waivers {
		if w.Rule == RuleAssertionFreeTest {
			covered = true
		}
	}
	if !covered {
		t.Fatalf("waiver must cover assertion-free-test, got waivers=%+v", res.Waivers)
	}
}

func TestBlockPyTypedHeadersAndPredicates(t *testing.T) {
	res := runAuditOnFiles(t, map[string]string{
		"tests/test_typed.py": `from playwright.sync_api import expect


def is_valid(x: object) -> bool:
    return x is not None


def test_typed_header_with_call_predicate() -> None:
    user = get_user()
    assert is_valid(user)
    assert user.is_active()


def test_playwright_expect() -> None:
    expect(page).to_have_title("QA Home")


def test_weak_none_check() -> None:
    res = call()
    assert res is not None
`,
	})
	got := rulesOf(res)
	if got[RuleAssertionFreeTest] != 0 {
		t.Errorf("typed headers + expect() must not be assertion-free, got %+v", res.Findings)
	}
	if got[RuleWeakOnlyAssert] != 1 {
		t.Errorf("only the `assert res is not None` test is weak-only, got %+v", res.Findings)
	}
}

func TestAuditJavaLineAndBlockRules(t *testing.T) {
	res := runAuditOnFiles(t, map[string]string{
		"src/test/java/com/example/qa/SampleTest.java": `package com.example.qa;

import org.junit.jupiter.api.Disabled;
import org.junit.jupiter.api.Test;
import static org.junit.jupiter.api.Assertions.*;
import static com.microsoft.playwright.assertions.PlaywrightAssertions.assertThat;

class SampleTest {
    @Test
    void cleanJUnitAndPlaywright() {
        assertEquals("ok", status());
        assertThat(page).hasTitle("QA Home");
    }

    @Test
    void noAssertions() {
        doSomething();
    }

    @Test
    void weakOnly() {
        assertNotNull(fetch());
    }

    @Disabled("flaky")
    @Test
    void skippedNotDoubleReported() {
        doSomething();
    }

    @Test
    void sleepAndSwallow() throws Exception {
        Thread.sleep(500);
        try {
            submit();
        } catch (Exception e) {
            return;
        }
        assertEquals(200, code());
    }

    // qakit-waiver: owner=@alice expires=2027-01-01 reason="migration stub"
    @Test
    void waivedEmpty() {
        doSomething();
    }
}
`,
	})
	got := rulesOf(res)
	if got[RuleAssertionFreeTest] != 1 {
		t.Errorf("want 1 Java assertion-free-test, got %d (%+v)", got[RuleAssertionFreeTest], res.Findings)
	}
	if got[RuleWeakOnlyAssert] != 1 {
		t.Errorf("want 1 Java weak-only-assert, got %d (%+v)", got[RuleWeakOnlyAssert], res.Findings)
	}
	if got[RuleSkipTest] != 1 {
		t.Errorf("want 1 Java skip-test, got %d (%+v)", got[RuleSkipTest], res.Findings)
	}
	if got[RuleHardSleep] != 1 {
		t.Errorf("want 1 Java hard-sleep, got %d (%+v)", got[RuleHardSleep], res.Findings)
	}
	if got[RuleSwallowedError] != 1 {
		t.Errorf("want 1 Java swallowed-error, got %d (%+v)", got[RuleSwallowedError], res.Findings)
	}
	if len(res.Waivers) != 1 || res.Waivers[0].Rule != RuleAssertionFreeTest {
		t.Errorf("expected waiver above @Test to cover assertion-free-test, got waivers=%+v", res.Waivers)
	}
}

func TestAuditCSharpLineAndBlockRules(t *testing.T) {
	res := runAuditOnFiles(t, map[string]string{
		"Tests/SampleTests.cs": `using Microsoft.Playwright;
using Xunit;

namespace QaTests.Tests;

public class SampleTests
{
    [Fact]
    public async Task CleanPlaywrightTest()
    {
        await Assertions.Expect(page.Locator("h1")).ToHaveTextAsync("Welcome");
    }

    [Fact]
    public void NoAssertions()
    {
        DoSomething();
    }

    [Fact]
    public void WeakOnly()
    {
        Assert.NotNull(Fetch());
    }

    [Fact(Skip = "flaky")]
    public void SkippedNotDoubleReported()
    {
        DoSomething();
    }

    [Fact]
    public async Task DelayAndSwallow()
    {
        await Task.Delay(500);
        try
        {
            await SubmitAsync();
        }
        catch (Exception)
        {
            return;
        }
        Assert.Equal(200, Code());
    }

    // qakit-waiver: owner=@alice expires=2027-01-01 reason="migration stub"
    [Fact]
    public void WaivedEmpty()
    {
        DoSomething();
    }
}
`,
	})
	got := rulesOf(res)
	if got[RuleAssertionFreeTest] != 1 {
		t.Errorf("want 1 C# assertion-free-test, got %d (%+v)", got[RuleAssertionFreeTest], res.Findings)
	}
	if got[RuleWeakOnlyAssert] != 1 {
		t.Errorf("want 1 C# weak-only-assert, got %d (%+v)", got[RuleWeakOnlyAssert], res.Findings)
	}
	if got[RuleSkipTest] != 1 {
		t.Errorf("want 1 C# skip-test, got %d (%+v)", got[RuleSkipTest], res.Findings)
	}
	if got[RuleHardSleep] != 1 {
		t.Errorf("want 1 C# hard-sleep, got %d (%+v)", got[RuleHardSleep], res.Findings)
	}
	if got[RuleSwallowedError] != 1 {
		t.Errorf("want 1 C# swallowed-error, got %d (%+v)", got[RuleSwallowedError], res.Findings)
	}
	if len(res.Waivers) != 1 || res.Waivers[0].Rule != RuleAssertionFreeTest {
		t.Errorf("expected waiver above [Fact] to cover assertion-free-test, got waivers=%+v", res.Waivers)
	}
}
