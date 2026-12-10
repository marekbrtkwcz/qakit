import fs from "node:fs";
import path from "node:path";
import { expect, test as setup } from "@playwright/test";

const authFile = path.resolve(".auth/user.json");

// Authenticate once via API and persist browser storageState for all E2E specs.
// Avoids repeating UI login in every test (qa-web-e2e rule).
setup("authenticate via API and save storageState", async ({ request }) => {
  const authUrl = process.env.AUTH_API_URL || "";
  const email = process.env.AUTH_USER_EMAIL || "";
  const password = process.env.AUTH_USER_PASSWORD || "";

  setup.skip(
    !authUrl || !email || !password,
    "Set AUTH_API_URL, AUTH_USER_EMAIL, and AUTH_USER_PASSWORD to generate .auth/user.json",
  );

  const response = await request.post(authUrl, {
    data: { email, password },
  });
  expect(response.ok(), `API auth setup failed with HTTP ${response.status()}`).toBe(true);

  fs.mkdirSync(path.dirname(authFile), { recursive: true });
  await request.storageState({ path: authFile });
});
