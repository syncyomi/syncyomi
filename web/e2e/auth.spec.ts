import { test, expect, type Page } from "@playwright/test";
import { PASSKEY_ORIGIN } from "./constants";

const USER = "e2euser";
const PASS = "e2epassword123";
const NEW_PASS = "e2e-new-password-456";

async function login(page: Page) {
  await page.goto("/login");
  await page.getByLabel("Username").fill(USER);
  await page.getByLabel("Password", { exact: true }).fill(PASS);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(/\/overview$/);
}

async function signOut(page: Page) {
  await page.getByRole("button", { name: new RegExp(`^${USER} Signed in`) }).click();
  await page.getByRole("menuitem", { name: "Sign out" }).click();
}

async function openSettings(page: Page) {
  await page.getByRole("link", { name: "Settings" }).click();
  await expect(page).toHaveURL(/\/settings$/);
}

async function recordStoredCredentials(page: Page) {
  await page.addInitScript(() => {
    const stored: { id: string; password: unknown }[] = [];
    Object.assign(window, { storedCredentials: stored });
    const original = navigator.credentials.store.bind(navigator.credentials);
    navigator.credentials.store = (credential) => {
      stored.push({ id: credential.id, password: Reflect.get(credential, "password") });
      return original(credential);
    };
  });
}

async function storedCredentials(page: Page) {
  return page.evaluate(() => Reflect.get(window, "storedCredentials"));
}

async function fillPasswordForm(page: Page, current: string, next: string) {
  await page
    .getByRole("textbox", { name: "Current password", exact: true })
    .fill(current);
  await page
    .getByRole("textbox", { name: "New password", exact: true })
    .fill(next);
  await page
    .getByRole("textbox", { name: "Confirm new password", exact: true })
    .fill(next);
  await page.getByRole("button", { name: /change password/i }).click();
}

// One shared backend + DB, so the single-user constraint forces an order:
// onboarding (test 1) creates the account, the rest log in as that user. Each
// test gets a fresh browser context, so no cookie/localStorage leaks between them.
test.describe.serial("auth", () => {
  test("onboarding creates the first account", async ({ page }) => {
    await recordStoredCredentials(page);
    await page.goto("/");
    // Fresh DB has no users, so /login bounces to onboarding.
    await expect(page).toHaveURL(/onboard/);

    await page.getByLabel("Username").fill(USER);
    await page.getByLabel("Password", { exact: true }).fill(PASS);
    await page.getByLabel("Confirm password", { exact: true }).fill(PASS);
    await page.getByRole("button", { name: /create account/i }).click();

    // Onboard awaits its login before navigating, so the session cookie is set
    // and the app loads: the root lands on /overview without bouncing to login.
    await expect(page).toHaveURL(/\/overview$/);
    expect(await storedCredentials(page)).toEqual([{ id: USER, password: PASS }]);
  });

  test("login sets a working, non-Secure session cookie over http", async ({
    page,
    context,
  }) => {
    await login(page);

    // Browser-level guard for the fix: gorilla/sessions 1.4.0 defaulted the
    // cookie to Secure, which browsers drop on plain http, breaking IP:PORT.
    const session = (await context.cookies()).find(
      (c) => c.name === "user_session",
    );
    expect(session, "user_session cookie must be set").toBeTruthy();
    expect(session!.secure, "cookie must not be Secure over http").toBe(false);
    expect(session!.httpOnly, "cookie must be HttpOnly").toBe(true);

    // The loaded first-run checklist proves the API accepted the cookie: a
    // rejected session would 401 and the client redirects to /login.
    await expect(page.getByRole("heading", { name: "Get set up" })).toBeVisible();
  });

  test("wrong credentials are rejected", async ({ page }) => {
    await page.goto("/login");
    await page.getByLabel("Username").fill(USER);
    await page.getByLabel("Password", { exact: true }).fill("wrong-password");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();

    await expect(page.getByText(/incorrect username or password/i)).toBeVisible();
    await expect(page).toHaveURL(/login/);
  });

  test("unauthenticated access to a protected route redirects to login", async ({
    page,
  }) => {
    await page.goto("/settings");
    await expect(page).toHaveURL(/login/);
  });

  test("the change password address of password managers opens settings once signed in", async ({
    page,
  }) => {
    await login(page);

    await page.goto("/.well-known/change-password");

    await expect(page).toHaveURL(/\/settings$/);
    await expect(page.getByRole("heading", { level: 2, name: "Password" })).toBeVisible();
  });

  test("the change password address of password managers asks a signed out visitor to sign in", async ({
    page,
  }) => {
    await page.goto("/.well-known/change-password");

    await expect(page).toHaveURL(/login/);
  });

  test("logout ends the session", async ({ page }) => {
    await login(page);

    await signOut(page);
    await expect(page).toHaveURL(/login/);
  });

  test("what's new opens from the sidebar and survives a reload", async ({ page }) => {
    await login(page);

    await page.getByRole("link", { name: "What's new" }).click();
    await expect(page).toHaveURL(/\/whats-new$/);
    await expect(page.getByRole("heading", { level: 1, name: "What's new" })).toBeVisible();
    await expect(page.getByRole("heading", { level: 2, name: "v1.8.1" })).toBeVisible();

    await page.reload();
    await expect(page).toHaveURL(/\/whats-new$/);
    await expect(page.getByRole("heading", { level: 2, name: "v1.8.1" })).toBeVisible();
  });

  test("what's new reveals older releases in steps", async ({ page }) => {
    await login(page);
    await page.getByRole("link", { name: "What's new" }).click();
    const releases = page.getByRole("list", { name: "Releases" }).getByRole("heading", { level: 2 });
    await expect(releases).toHaveCount(5);

    await page.getByRole("button", { name: "Show older releases" }).click();

    await expect(releases).toHaveCount(15);
    await expect(releases.nth(5)).toBeFocused();
  });

  test("a wrong current password is rejected and keeps the session", async ({
    page,
  }) => {
    await login(page);
    await openSettings(page);

    await fillPasswordForm(page, "not-the-password", NEW_PASS);

    await expect(page.getByText("Current password is incorrect")).toBeVisible();
    await expect(page).toHaveURL(/settings/);
  });

  test("changing the password signs out other sessions and swaps the working password", async ({
    page,
    browser,
  }) => {
    test.slow();
    await recordStoredCredentials(page);
    await login(page);
    const otherContext = await browser.newContext();
    const otherPage = await otherContext.newPage();
    await login(otherPage);

    await openSettings(page);
    await fillPasswordForm(page, PASS, NEW_PASS);
    await expect(page.getByText(/password changed/i)).toBeVisible();
    expect(await storedCredentials(page)).toEqual([{ id: USER, password: NEW_PASS }]);

    await page.reload();
    await expect(page).toHaveURL(/settings/);
    await otherPage.reload();
    await expect(otherPage).toHaveURL(/login/);
    await otherContext.close();

    await signOut(page);
    await expect(page).toHaveURL(/login/);

    await page.getByLabel("Username").fill(USER);
    await page.getByLabel("Password", { exact: true }).fill(PASS);
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(page.getByText(/incorrect username or password/i)).toBeVisible();

    await page.getByLabel("Password", { exact: true }).fill(NEW_PASS);
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(page).toHaveURL(/\/overview$/);
  });

  test.describe("passkeys", () => {
    async function loginAtPasskeyOrigin(page: Page) {
      await page.goto(`${PASSKEY_ORIGIN}/login`);
      await page.getByLabel("Username").fill(USER);
      await page.getByLabel("Password", { exact: true }).fill(NEW_PASS);
      await page.getByRole("button", { name: "Sign in", exact: true }).click();
      await expect(page).toHaveURL(/\/overview$/);
    }

    async function addVirtualAuthenticator(page: Page) {
      const client = await page.context().newCDPSession(page);
      await client.send("WebAuthn.enable");
      await client.send("WebAuthn.addVirtualAuthenticator", {
        options: {
          protocol: "ctap2",
          transport: "internal",
          hasResidentKey: true,
          hasUserVerification: true,
          isUserVerified: true,
          automaticPresenceSimulation: true,
        },
      });
    }

    async function addPasskey(page: Page, name: string, password: string) {
      await page.getByRole("button", { name: "Add passkey" }).click();
      await page.getByRole("textbox", { name: "Name", exact: true }).fill(name);
      await page
        .getByRole("textbox", { name: "Password", exact: true })
        .fill(password);
      await page.getByRole("button", { name: "Add passkey" }).click();
    }

    test("adding a passkey needs the current password", async ({ page }) => {
      await addVirtualAuthenticator(page);
      await loginAtPasskeyOrigin(page);
      await openSettings(page);

      await addPasskey(page, "Work laptop", "not-the-password");

      await expect(
        page.getByText("Current password is incorrect"),
      ).toBeVisible();
      await expect(page.getByText("No passkeys yet.")).toBeVisible();
    });

    test("a passkey added in settings signs in from the login page", async ({
      page,
    }) => {
      test.slow();
      await addVirtualAuthenticator(page);
      await loginAtPasskeyOrigin(page);
      await openSettings(page);

      await addPasskey(page, "Work laptop", NEW_PASS);
      await expect(page.getByText("Passkey added.")).toBeVisible();
      await expect(page.getByText("Work laptop")).toBeVisible();

      await signOut(page);
      await expect(page).toHaveURL(/login/);
      await page.getByRole("button", { name: "Use a passkey" }).click();

      await expect(page).toHaveURL(/\/overview$/);
    });

    test("a removed passkey is gone", async ({ page }) => {
      await addVirtualAuthenticator(page);
      await loginAtPasskeyOrigin(page);
      await openSettings(page);
      await expect(page.getByText("Work laptop")).toBeVisible();

      await page
        .getByRole("button", { name: "Remove passkey Work laptop" })
        .click();
      await page.getByRole("button", { name: "Remove passkey", exact: true }).click();

      await expect(page.getByText("Passkey removed.")).toBeVisible();
      await expect(page.getByText("No passkeys yet.")).toBeVisible();
    });
  });

  test("the first run walks from a new key to a connected device", async ({ page, request }) => {
    await page.goto("/login");
    await page.getByLabel("Username").fill(USER);
    await page.getByLabel("Password", { exact: true }).fill(NEW_PASS);
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(page).toHaveURL(/\/overview$/);
    await expect(page.getByRole("heading", { level: 1, name: "Welcome to SyncYomi" })).toBeVisible();

    await page.getByRole("button", { name: "Create key" }).click();
    await page.getByLabel("Name").fill("phone");
    await page.getByRole("button", { name: "Create key" }).click();
    await expect(page.getByText('Created "phone".')).toBeVisible();

    await page.getByRole("button", { name: "Connect device" }).click();
    const connect = page.getByRole("dialog", { name: 'Connect a device to "phone"' });
    await expect(connect.getByText("Waiting for the device…")).toBeVisible();
    await connect.getByRole("button", { name: "Show API key" }).click();
    const serverAddress = connect.locator("dt", { hasText: "Server address" }).locator("xpath=following-sibling::dd[1]");
    await expect(serverAddress).toContainText(/This computer's address on your network\.|A phone can't reach localhost\./);
    await expect(serverAddress).not.toContainText("127.0.0.1");
    await expect(serverAddress).not.toContainText("192.168.1.20");
    const keyValue = connect.locator("dt", { hasText: "API key" }).locator("xpath=following-sibling::dd[1]//code");
    const apiKey = (await keyValue.textContent())?.trim() ?? "";
    expect(apiKey).toMatch(/^[0-9a-f]{32}$/);

    for (const event of ["SYNC_STARTED", "SYNC_SUCCESS"]) {
      const reported = await request.post("/api/sync/event", {
        headers: { "X-API-Token": apiKey, "X-Device-ID": "e2e-pixel", "X-Device-Name": "Pixel 9" },
        data: { event },
      });
      expect(reported.status()).toBe(204);
    }

    await expect(connect.getByRole("status").filter({ hasText: "Pixel 9 connected" })).toHaveCount(1, {
      timeout: 15_000,
    });
    await expect(connect.getByText("Waiting for the device…")).toHaveCount(0);
    await connect.getByRole("button", { name: "Done" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();
    await expect(page.getByText("Pixel 9 synced to phone")).toBeVisible();
  });

  test("a renamed device keeps its name after a reload until the name is reset", async ({ page }) => {
    await page.goto("/login");
    await page.getByLabel("Username").fill(USER);
    await page.getByLabel("Password", { exact: true }).fill(NEW_PASS);
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(page).toHaveURL(/\/overview$/);
    const showDevices = async () => {
      const details = page.getByRole("button", { name: /^(Show|Hide) details for phone$/ });
      await expect(details).toBeVisible();
      if ((await details.getAttribute("aria-expanded")) !== "true") await details.click();
    };

    await page.goto("/keys");
    await showDevices();
    await page.getByRole("button", { name: "Rename Pixel 9" }).click();
    const rename = page.getByRole("dialog", { name: "Rename device" });
    await expect(rename.getByLabel("Name")).toHaveValue("Pixel 9");
    await rename.getByLabel("Name").fill("Kitchen tablet");
    await rename.getByLabel("Name").press("Enter");
    await expect(rename).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Rename Kitchen tablet" })).toBeFocused();

    await page.reload();
    await showDevices();
    await expect(page.getByRole("button", { name: "Rename Kitchen tablet" })).toBeVisible();

    await page.getByRole("button", { name: "Rename Kitchen tablet" }).click();
    await expect(rename.getByText('Reported as "Pixel 9".')).toBeVisible();
    await rename.getByRole("button", { name: "Reset name" }).click();
    await expect(rename).toHaveCount(0);
    await page.reload();
    await showDevices();
    await expect(page.getByRole("button", { name: "Rename Pixel 9" })).toBeVisible();
  });
});
