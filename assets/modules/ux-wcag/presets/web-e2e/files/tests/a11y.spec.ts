// Requires @axe-core/playwright (included in the web-e2e package.json; for older
// scaffolds run: npm i -D @axe-core/playwright).
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const WCAG_TAGS = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"];

test.describe("Accessibility (WCAG 2.1 AA)", () => {
  test("home page has no critical or serious axe violations", async ({ page }) => {
    await page.goto("/");

    const results = await new AxeBuilder({ page }).withTags(WCAG_TAGS).analyze();
    const blocking = results.violations.filter(
      (v) => v.impact === "critical" || v.impact === "serious"
    );

    expect(blocking.map((v) => `${v.id}: ${v.help}`)).toEqual([]);
  });

  test("keyboard Tab moves focus to a visible element", async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto("/");

    await page.keyboard.press("Tab");
    await expect(page.locator(":focus")).toBeVisible();
  });
});
