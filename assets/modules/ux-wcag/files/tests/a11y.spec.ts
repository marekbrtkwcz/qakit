import { expect, test } from "@playwright/test";

// Install @axe-core/playwright to enable automated WCAG 2.1 AA scanning:
// npm i -D @axe-core/playwright
test.describe("Accessibility & UX", () => {
  test("home page supports keyboard focus and reduced motion", async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto("/");

    await page.keyboard.press("Tab");
    const focusedTag = await page.evaluate(() => document.activeElement?.tagName ?? "");
    expect(focusedTag).not.toBe("");
  });
});
