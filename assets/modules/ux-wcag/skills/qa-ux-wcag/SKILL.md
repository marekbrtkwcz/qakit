---
name: qa-ux-wcag
description: Enforce deterministic WCAG 2.2 AA accessibility (axe-core, keyboard navigation, target size, reflow at 320px, forced-colors/high-contrast, reduced-motion visual checks) and heuristic UX auditing standards.
---

# UX & WCAG 2.2 AA Accessibility Standards (Constraints Only)

## Deterministic Checks
- **axe-core Gate (WCAG 2.2 AA):** Fail on any `critical` or `serious` violation across `wcag2a`, `wcag2aa`, `wcag21a`, `wcag21aa`, and `wcag22aa`.
- **Keyboard-Only & Focus Visibility:** Verify focus order, visible focus rings, Focus Not Obscured (WCAG 2.4.11), Escape-to-close on dialogs, and absence of keyboard traps using real Tab/Shift+Tab/Enter/Escape input.
- **Target Size & Dragging Alternatives (WCAG 2.2):** Interactive targets must meet at least `24x24` CSS px (or spacing exception), and any drag interaction must have a single-pointer/keyboard alternative.
- **Reflow & Zoom (200% / 320px):** Assert zero horizontal overflow (`scrollWidth <= innerWidth + 1`) at `320px` viewport width (WCAG 1.4.10).
- **Dark / High-Contrast & Reduced Motion:** Run accessibility checks under `forcedColors: "active"` and `reducedMotion: "reduce"`, and disable CSS animations (`animations: "disabled"`) before visual regression screenshots.

## Non-Negotiable Rules
- Never suppress axe-core rules globally; document any narrow element-level exception in `AGENTS.md` with an owner and issue reference.
- Separate deterministic automated checks from heuristic UX review (`qa-ux-auditor`), which must obey the Approval Gate before changing UI or test code.
