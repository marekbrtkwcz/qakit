// Requires @axe-core/playwright (included in the web-e2e package.json; for older
// scaffolds run: npm i -D @axe-core/playwright).
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "../src/fixtures/test.js";

const WCAG_TAGS = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

// Extend with key app routes (authenticated views, forms, modals) via QAKIT_A11Y_ROUTES="/,/login,/settings".
const rawRoutes = (process.env.QAKIT_A11Y_ROUTES ?? "")
  .split(",")
  .map((route) => route.trim())
  .filter(Boolean);
const ROUTES = rawRoutes.length > 0 ? rawRoutes : ["/"];

for (const route of ROUTES) {
  test.describe(`Accessibility (WCAG 2.2 AA) — ${route}`, () => {
    test("has no critical or serious axe violations", async ({ page }) => {
      await page.goto(route);

      const results = await new AxeBuilder({ page }).withTags(WCAG_TAGS).analyze();
      const blocking = results.violations.filter((v) => v.impact === "critical" || v.impact === "serious");

      expect(blocking.map((v) => `${v.id}: ${v.help}`)).toEqual([]);
    });

    test("keyboard Tab moves focus to a visible, unobscured element (WCAG 2.4.11)", async ({ page }) => {
      await page.emulateMedia({ reducedMotion: "reduce" });
      await page.goto(route);

      await page.keyboard.press("Tab");
      const focused = page.locator(":focus");
      await expect(focused).toBeVisible();

      const obscured = await focused.evaluate((el) => {
        const rect = el.getBoundingClientRect();
        if (rect.width === 0 || rect.height === 0) {
          return "focused element has zero dimensions";
        }
        const cx = rect.left + rect.width / 2;
        const cy = rect.top + rect.height / 2;
        if (cx < 0 || cy < 0 || cx > window.innerWidth || cy > window.innerHeight) {
          return "focused element center is outside the viewport";
        }
        const hit = document.elementFromPoint(cx, cy);
        if (!hit) {
          return "no element found at focused center";
        }
        if (hit === el || el.contains(hit) || hit.contains(el)) {
          return null;
        }
        return `obscured by <${hit.tagName.toLowerCase()}>`;
      });

      expect(obscured).toBeNull();
    });

    test("interactive targets meet minimum 24x24 CSS px size or spacing (WCAG 2.5.8)", async ({ page }) => {
      await page.goto(route);

      const undersized = await page.evaluate(() => {
        const MIN_PX = 24;
        const RADIUS = MIN_PX / 2;
        const selector = 'button, [role="button"], input:not([type="hidden"]), select, textarea, a[href]';
        const elements = Array.from(document.querySelectorAll<HTMLElement>(selector));

        const visible = elements
          .map((el) => ({ el, rect: el.getBoundingClientRect(), style: window.getComputedStyle(el) }))
          .filter(
            ({ rect, style }) =>
              rect.width > 0 && rect.height > 0 && style.visibility !== "hidden" && style.display !== "none",
          );

        const violations: string[] = [];
        for (let i = 0; i < visible.length; i++) {
          const item = visible[i];
          // WCAG 2.5.8 inline exception: text links constrained by line-height.
          if (item.el.tagName === "A" && item.style.display === "inline") {
            continue;
          }
          if (item.rect.width >= MIN_PX && item.rect.height >= MIN_PX) {
            continue;
          }

          // WCAG 2.5.8 spacing exception: 24px-diameter circle centered on target intersects
          // neither another target's box nor another undersized target's 24px circle.
          const cx = item.rect.left + item.rect.width / 2;
          const cy = item.rect.top + item.rect.height / 2;
          const tooClose = visible.some((other, j) => {
            if (i === j) return false;
            const nearestX = Math.max(other.rect.left, Math.min(cx, other.rect.right));
            const nearestY = Math.max(other.rect.top, Math.min(cy, other.rect.bottom));
            if (Math.hypot(cx - nearestX, cy - nearestY) < RADIUS) {
              return true;
            }
            if (other.rect.width < MIN_PX || other.rect.height < MIN_PX) {
              const ocx = other.rect.left + other.rect.width / 2;
              const ocy = other.rect.top + other.rect.height / 2;
              return Math.hypot(cx - ocx, cy - ocy) < MIN_PX;
            }
            return false;
          });

          if (tooClose) {
            const label = (item.el.textContent || item.el.getAttribute("aria-label") || item.el.tagName).trim();
            violations.push(
              `${item.el.tagName.toLowerCase()}("${label.slice(0, 32)}"): ${Math.round(item.rect.width)}x${Math.round(item.rect.height)}px`,
            );
          }
        }
        return violations;
      });

      expect(undersized).toEqual([]);
    });

    test("reflows cleanly at 320px viewport without horizontal overflow (WCAG 1.4.10)", async ({ page }) => {
      await page.setViewportSize({ width: 320, height: 640 });
      await page.goto(route);

      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      expect(overflow, "Horizontal scroll detected at 320px viewport").toBeLessThanOrEqual(1);
    });

    test("maintains accessibility in forced-colors and increased-contrast modes", async ({ page }) => {
      for (const media of [
        { forcedColors: "active" as const, reducedMotion: "reduce" as const },
        { contrast: "more" as const, reducedMotion: "reduce" as const },
      ]) {
        await page.emulateMedia(media);
        await page.goto(route);

        const results = await new AxeBuilder({ page }).withTags(WCAG_TAGS).analyze();
        const blocking = results.violations.filter((v) => v.impact === "critical" || v.impact === "serious");

        expect(blocking.map((v) => `${v.id}: ${v.help}`)).toEqual([]);
      }
    });
  });
}
