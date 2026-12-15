# Hybrid & Cross-Platform Apps (Appium / WebdriverIO / Maestro)

Mobile apps are rarely one native toolkit: React Native and Flutter render through their own bridge layers, hybrid apps embed a WebView, and both platforms gate features behind system permission dialogs and deep links. These layers need different locators and different driving strategies — never XPath, never fixed sleeps.

## React Native (`testID` vs `accessibilityLabel`)

- RN exposes locators differently per platform: `testID` surfaces as the accessibility identifier on iOS and as a resource id on Android, while `accessibilityLabel` surfaces as the content description (the Appium `~` accessibility id on Android). An iOS element carrying an `accessibilityLabel` answers to its identifier, but on Android a bare `testID` is not reachable through `~` — there the label is what `~` matches.
- **Rule:** set both in the app source (`testID="login-button"` plus a human `accessibilityLabel`), keep per-platform locators (`~` vs `id=`/resource id) inside one Screen Object getter, and verify with an inspector on each platform before encoding an assumption. Never fall back to XPath or resource-id chains.

## Flutter (Semantics)

- Flutter does not render native views; everything is a canvas. Enable the **Semantics** tree (Appium Flutter driver / `appium:automationName: "Flutter"`, or the Espresso driver with semantic scrolling) — without it, nothing is locatable.
- Expose stable ids in the widget tree: `Semantics(label: "login_button", button: true, child: ...)` or `key: ValueKey('login_button')` with the Flutter integration_test/Appium key mapping.
- Locate via the semantic label (`~login_button` / `flutter: key`), assert via `Semantics` attributes (checked, enabled), and use the driver's `waitFor` conditions — Flutter animations must settle before assertions.

## WebView Context Switching (`NATIVE_APP` ↔ `WEBVIEW`)

- Hybrid apps (Cordova/Capacitor, React Native WebView, in-app browsers) run page content inside a WebView context:
  ```ts
  // NATIVE_APP → WEBVIEW
  await driver.switchContext("WEBVIEW_1");        // inspect await driver.getContexts() first
  await $(".chained-css-selector");               // inside the WebView, CSS selectors win
  // back to native
  await driver.switchContext("NATIVE_APP");
  ```
- **Never switch blindly to index `WEBVIEW_1`**: enumerate `driver.getContexts()` and match the handle, contexts reorder across runs.
- All web-side waits stay condition-based (`waitForDisplayed`); context switches must be re-verified after app background/foreground — the WebView handle can change.

## Deep Links

- Prefer deep links (`myapp://item/42`, `https://app.example.com/item/42` with App Links / Universal Links) over driving the whole navigation through the UI — they cut whole screens of flaky setup:
  ```ts
  await driver.execute("mobile: deepLink", { url: "myapp://item/42", package: config.appPackage }); // Android (UiAutomator2)
  await driver.execute("mobile: launchApp", { bundleId: config.bundleId, arguments: ["-d", "myapp://item/42"] }); // iOS (XCUITest)
  ```
- Keep the scheme/host in `.env` (`DEEP_LINK_SCHEME`) like every other coordinate — never hardcode it in specs.
- Assert the destination screen via a stable element (`waitForDisplayed` on `~item-title`), not via the current activity.

## System Permission Dialogs

- Permission dialogs (camera, location, notifications) are **system surfaces**, not app surfaces: Appium cannot see them in the app context.
- **Deterministic setup over dismissal:** prefer pre-granting permissions so the dialog never appears:
  - Android: `adb shell pm grant <package> android.permission.CAMERA` (or `appium:autoGrantPermissions: true`).
  - iOS: reset usage descriptions and drive `autoAcceptAlerts` in capabilities, or mock the native alert via `driver.execute("mobile: alert", ...)`.
- When the dialog must be exercised as a test subject, use the platform API (`mobile: acceptAlert` on XCUITest) inside a dedicated Screen Object helper — one place, commented, and never with a `pause` before it.
