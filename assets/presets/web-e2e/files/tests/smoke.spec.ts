import { expect, test } from "../src/fixtures/test.js";
import { HomePage } from "../src/pages/HomePage.js";

test.describe("Smoke", () => {
  test("home page renders primary heading", async ({ page }) => {
    const home = new HomePage(page);
    await home.goto();
    await expect(home.mainHeading).toBeVisible();
  });
});
