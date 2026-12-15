# Mixed / Legacy UI & Controlled Browser-Side JS (Playwright)

Playwright excels with semantic web-first locators (`getByRole`, `getByLabel`, `getByTestId`, `frameLocator`), but real-world applications frequently mix modern frameworks (React, Vue, Angular) with legacy or specialized UI layers (ExtJS, WebForms, Vaadin, JSP, Canvas, virtualized grids, deep iframes, Shadow DOM).

## Escalation Ladder
1. **Native Playwright first:** `getByRole`, `getByLabel`, `getByTestId`, `frameLocator`, `locator` scoped to a stable container.
2. **Inspect the live DOM & framework docs:** Before writing custom selectors, inspect the rendered DOM (e.g., via Playwright Inspector / DevTools / Playwright MCP) and check the framework's public client-side API or ARIA/DOM attributes.
3. **Encapsulated browser-side JS (`src/components/`):** When native primitives cannot observe or drive a widget reliably (e.g., ExtJS `ComponentQuery` / Store load state, virtualized grid scroll-to-row, Canvas hit-testing, custom rich-text editors), encapsulate minimal browser-side JS inside a dedicated Component helper — **never** scatter raw `page.evaluate(...)` inside `tests/`.

## Rules for Browser-Side JS Helpers
- **Read-only state waits with `page.waitForFunction`:** Wait for a concrete, deterministic condition (e.g., framework store idle, pending animations settled), never `page.waitForTimeout(...)`.
- **Prefer `locator.evaluate` over global `page.evaluate`:** Scope JS execution to the specific DOM element whenever possible.
- **Forbid auto-generated IDs:** Never target ephemeral framework IDs (`#ext-gen1042`, `#textfield-1034-inputEl`, `#button-1021`). Anchor on stable semantic attributes (`data-testid`, `data-componentid`, `itemId`, accessible labels, or container headings).
- **Document the boundary:** Record which legacy/mixed areas exist and which `src/components/` helpers wrap them in the project's `AGENTS.md`.

## Example: Encapsulated Legacy Widget Helper (`src/components/LegacyGrid.ts`)

```ts
import type { Locator, Page } from "@playwright/test";

export class LegacyGrid {
  readonly root: Locator;

  constructor(private readonly page: Page, containerTestId: string) {
    this.root = page.getByTestId(containerTestId);
  }

  /** Wait until the framework store finishes loading rows (no hard sleeps). */
  async waitUntilReady(storeId: string): Promise<void> {
    await this.page.waitForFunction(
      (id) => {
        const w = window as unknown as {
          Ext?: { getStore?: (k: string) => { isLoading?: () => boolean } | undefined };
        };
        const store = w.Ext?.getStore?.(id);
        return store ? !store.isLoading?.() : true;
      },
      storeId,
    );
  }

  /** Read visible row text from a custom virtualized table cell. */
  async cellText(rowIndex: number, colIndex: number): Promise<string> {
    const cell = this.root.locator(`[role="row"]`).nth(rowIndex).locator(`[role="gridcell"]`).nth(colIndex);
    return cell.evaluate((el) => (el.textContent ?? "").trim());
  }
}
```
