---
name: qa-ux-wcag
description: Enforce deterministic accessibility (axe-core, keyboard navigation, reduced-motion visual checks) and heuristic UX auditing standards.
---

# UX & WCAG Accessibility Standards (Constraints Only)

## Deterministic Checks
- **axe-core Gate:** Fail on any `critical` or `serious` WCAG 2.1 AA violation (`wcag2a`, `wcag2aa`, `wcag21a`, `wcag21aa`).
- **Keyboard-Only Navigation:** Verify focus order, visible focus rings, Escape-to-close on dialogs, and absence of keyboard traps using real Tab/Shift+Tab/Enter/Escape input.
- **Reduced-Motion Visual Checks:** Disable CSS animations (`animations: "disabled"` / `reducedMotion: "reduce"`) before capturing visual regression screenshots.

## Non-Negotiable Rules
- Never suppress axe-core rules globally; document any narrow element-level exception in `AGENTS.md` with an owner and issue reference.
- Separate deterministic automated checks from heuristic UX review (`qa-ux-auditor`), which must obey the Approval Gate before changing UI or test code.
