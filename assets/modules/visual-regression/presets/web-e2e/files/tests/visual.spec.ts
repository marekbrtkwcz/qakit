import { expect, test } from "@playwright/test";

const visualBaseURL = process.env.VISUAL_BASE_URL ?? "";

test.describe("visual regression", () => {
	// qakit-optin: env=VISUAL_BASE_URL reason="visual snapshot suite requires a pinned browser/OS baseline"
	test.skip(!visualBaseURL, "Set VISUAL_BASE_URL to run visual regression checks");

	test("landing hero matches baseline", async ({ page }) => {
		await page.setViewportSize({ width: 1280, height: 720 });
		await page.clock.setFixedTime(new Date("2026-01-15T12:00:00Z"));
		await page.goto(visualBaseURL, { waitUntil: "networkidle" });
		await page.evaluate(() => document.fonts.ready);

		const dynamicMask = page.locator('[data-testid="timestamp"], [data-testid="live-badge"]');
		await expect(page.getByRole("main")).toMatchAriaSnapshot(`
			- main:
			  - heading [level=1]
		`);
		await expect(page).toHaveScreenshot("landing-hero.png", {
			animations: "disabled",
			mask: [dynamicMask],
			maxDiffPixelRatio: 0.01,
		});
	});
});
