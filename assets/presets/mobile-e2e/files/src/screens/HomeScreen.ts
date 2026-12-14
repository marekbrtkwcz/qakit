/**
 * Screen object for the home screen. Locators use accessibility ids / test
 * tags — never brittle XPath or index-based selectors.
 */
export class HomeScreen {
  get title() {
    return $('~home-title');
  }

  get loginButton() {
    return $('~login-button');
  }

  async waitForDisplayed(): Promise<void> {
    await this.title.waitForDisplayed({ timeout: 30_000 });
  }

  async tapLogin(): Promise<void> {
    await this.loginButton.waitForDisplayed({ timeout: 30_000 });
    await this.loginButton.click();
  }
}

export const homeScreen = new HomeScreen();
