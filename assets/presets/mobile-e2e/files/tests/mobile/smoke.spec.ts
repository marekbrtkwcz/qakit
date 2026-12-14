import { expect } from "@wdio/globals";
import { homeScreen } from "../../src/screens/HomeScreen.js";

describe("home screen", () => {
  it("shows the title and opens the login flow", async () => {
    await homeScreen.waitForDisplayed();
    await expect(homeScreen.title).toBeDisplayed();

    await homeScreen.tapLogin();
    await expect($('~login-screen')).toBeDisplayed();
  });
});
