import type { Locator, Page } from "@playwright/test";

export class HomePage {
  readonly mainHeading: Locator;

  constructor(private readonly page: Page) {
    this.mainHeading = page.getByRole("heading").first();
  }

  async goto(): Promise<void> {
    await this.page.goto("/");
  }
}
