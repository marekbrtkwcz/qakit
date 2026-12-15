---
name: qa-visual-regression
description: Enforce deterministic Playwright visual regression checks (toHaveScreenshot, disabled animations, masked dynamic regions, pinned OS/font baseline) and block blind --update-snapshots.
---

# QA Visual Regression Testing (Constraints Only)

## Non-Negotiable Rules
- **Pin Rendering Environment:** Never mix macOS, Windows, and Linux baselines. Generate and compare golden snapshots inside one pinned OS/container image (e.g. official Playwright Docker image) with bundled web fonts loaded before capture (`await page.evaluate(() => document.fonts.ready)`).
- **Disable Non-Deterministic Motion:** Always pass `animations: "disabled"` and explicit `viewport` + `deviceScaleFactor` on every `toHaveScreenshot(...)` assertion; never use `page.waitForTimeout(...)` to "let animations finish".
- **Mask Dynamic Regions:** Always mask volatile UI regions (`mask: [page.getByTestId("timestamp"), page.getByTestId("live-counter")]`) and freeze system time via `page.clock.setFixedTime(...)` before capturing.
- **Prefer Aria Snapshots Before Pixel Diffs:** Use `expect(region).toMatchAriaSnapshot(...)` for layout/accessibility structure (zero OS or font-rendering drift) and reserve pixel-diff `toHaveScreenshot(...)` for true visual styling checks.
- **Tight Tolerance Thresholds & WebP:** Keep `maxDiffPixelRatio` low (e.g. `<= 0.01`), prefer component-level screenshots (`expect(card).toHaveScreenshot(...)`) over brittle full-page captures, and use WebP (`type: "webp"`, Playwright `1.62+`) for smaller CI failure screenshots.
- **Zero Blind `--update-snapshots`:** Never run `--update-snapshots` / `-u` to turn a failing visual test green unless the production UI diff proves the visual change was intentional and a human reviewer inspects the visual diff image.
- **Respect Audit Guardrails:** Never silence flaky visual specs with `test.skip`, `force: true`, or blind retries; isolate the visual diff cause first (font race, cursor blink, scrollbar, or unmasked dynamic text).
