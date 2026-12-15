---
name: qa-ux-wcag
description: Enforce deterministic WCAG 2.2 AA accessibility (axe-core, keyboard navigation, target size, reflow at 320px, forced-colors/high-contrast, reduced-motion visual checks) and heuristic UX auditing standards.
---

# UX & WCAG 2.2 AA Accessibility Standards (Constraints Only)

## Deterministic Checks
- **axe-core Gate (WCAG 2.2 AA):** Fail on any `critical` or `serious` violation across `wcag2a`, `wcag2aa`, `wcag21a`, `wcag21aa`, and `wcag22aa`.
- **Keyboard-Only & Focus Visibility:** Verify focus order, visible focus rings, Focus Not Obscured (`2.4.11`), Escape-to-close on dialogs, focus restoration to the trigger, and absence of keyboard traps using real Tab/Shift+Tab/Enter/Escape input.
- **Target Size & Dragging Alternatives (WCAG 2.2):** Interactive targets must meet at least `24x24` CSS px (unless exempt by spacing — a `24px`-diameter circle centered on the target intersects neither another target nor another undersized target's `24px` circle — or inline, essential, UA-controlled, or equivalent exceptions, `2.5.8`), and any drag interaction must have a single-pointer/keyboard alternative (`2.5.7`).
- **Reflow & Zoom (200% / 320px):** Assert zero horizontal overflow (`scrollWidth <= innerWidth + 1`) at `320px` viewport width (`1.4.10`) and no loss of content or functionality at `200%` zoom (`1.4.4`).
- **Contrast & Reduced Motion:** Run accessibility checks under `forcedColors: "active"`, `contrast: "more"` (`prefers-contrast: more`), and `reducedMotion: "reduce"`; disable CSS animations (`animations: "disabled"`) before visual regression screenshots.

## WCAG 2.2 Manual-Only Criteria (A/AA)
- **Consistent Help (`3.2.6` A):** Help mechanisms appear in the same relative order across pages.
- **Redundant Entry (`3.3.7` A):** Previously entered user data in the same process is auto-populated or selectable rather than re-typed.
- **Accessible Authentication (`3.3.8` AA):** No cognitive function test (e.g., blocking password paste or puzzle-only CAPTCHA) without an accessible alternative.

## ARIA Pattern Contracts
- **Dialog / Modal:** `role="dialog"`, `aria-modal="true"`, `aria-labelledby`, focus trapped inside while open, Escape dismisses, focus returns to trigger on close.
- **Combobox & Tabs:** `role="combobox"` (`aria-expanded`, `aria-controls`) with `role="option"` (`aria-selected`); `role="tablist"` / `role="tab"` (`aria-selected`, `aria-controls`) / `role="tabpanel"` with arrow-key navigation.
- **Landmarks & Live Regions:** Single `<main>`, unique `aria-label` when multiple `<nav>` exist, `aria-live="polite"` / `role="status"` for status updates, `aria-live="assertive"` / `role="alert"` strictly for urgent errors.
- **ARIA Tree Snapshots:** Use Playwright `expect(landmark).toMatchAriaSnapshot(...)` to lock down heading hierarchy, roles, and accessible names without OS/font screenshot flakiness.

## Non-Negotiable Rules
- Never suppress axe-core rules globally; document any narrow element-level exception in `AGENTS.md` with an owner and issue reference.
- Separate deterministic automated checks from heuristic UX review (`qa-ux-auditor`), which must obey the Approval Gate before changing UI or test code.
