import { test as base, expect } from "@playwright/test";

// Extended Playwright test fixture enforcing zero uncaught page errors and zero
// unexpected HTTP 5xx responses in the background during every E2E spec.
export const test = base.extend({
  page: async ({ page }, use) => {
    const pageErrors: string[] = [];
    const serverErrors: string[] = [];

    page.on("pageerror", (err) => {
      pageErrors.push(err.message);
    });
    page.on("response", (res) => {
      if (res.status() >= 500) {
        serverErrors.push(`${res.status()} ${res.request().method()} ${res.url()}`);
      }
    });

    await use(page);

    expect(pageErrors, `Unexpected uncaught page errors:\n${pageErrors.join("\n")}`).toEqual([]);
    expect(serverErrors, `Unexpected HTTP 5xx responses:\n${serverErrors.join("\n")}`).toEqual([]);
  },
});

export { expect };
