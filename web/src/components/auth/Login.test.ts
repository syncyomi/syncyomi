import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia, setActivePinia } from "pinia";
import { ApiError } from "@/api/ApiError";
import { PasskeyPromptError } from "@/utils/passkeyErrors";
import { useAuthStore } from "@/store/auth/authStore";
import { bodyText, findButton, mountWithProviders } from "@/test/mountWithProviders";

const mocks = vi.hoisted(() => ({
  canOnboard: vi.fn(),
  capabilities: vi.fn(),
  login: vi.fn(),
  signInWithPasskey: vi.fn(),
  passkeysAvailable: vi.fn(),
  push: vi.fn(),
}));
vi.mock("@/api/APIClient", () => ({
  APIClient: {
    auth: {
      canOnboard: mocks.canOnboard,
      capabilities: mocks.capabilities,
      login: mocks.login,
    },
  },
}));
vi.mock("@/utils/passkeys", () => ({
  passkeysAvailable: mocks.passkeysAvailable,
  signInWithPasskey: mocks.signInWithPasskey,
}));
vi.mock("vue-router", () => ({ useRouter: () => ({ push: mocks.push }) }));

import Login from "./Login.vue";

const mountLogin = async () => {
  const pinia = createPinia();
  setActivePinia(pinia);
  const mounted = mountWithProviders(Login, {}, new QueryClient(), pinia);
  await flushPromises();
  return mounted;
};

const passkeyButton = () =>
  [...document.querySelectorAll("button")].find((b) => b.textContent?.includes("passkey"));

const field = (label: string): HTMLInputElement => {
  const element = [...document.querySelectorAll("label")].find(
    (candidate) => candidate.textContent?.trim() === label,
  );
  const input = document.getElementById(element?.htmlFor ?? "");
  if (!(input instanceof HTMLInputElement)) throw new Error(`No field labelled ${label}`);
  return input;
};

const describedText = (input: HTMLElement): string =>
  (input.getAttribute("aria-describedby") ?? "")
    .split(" ")
    .map((id) => document.getElementById(id)?.textContent?.trim() ?? "")
    .join(" ");

const type = async (label: string, value: string) => {
  field(label).value = value;
  field(label).dispatchEvent(new Event("input"));
  await flushPromises();
};

const submit = async () => {
  document.querySelector("form")?.dispatchEvent(new Event("submit", { cancelable: true }));
  await flushPromises();
};

const alertText = () => document.querySelector("[role='alert']")?.textContent?.trim() ?? "";

describe("Login", () => {
  beforeEach(() => {
    Object.values(mocks).forEach((mock) => mock.mockReset());
    mocks.canOnboard.mockRejectedValue(new Error("onboarding unavailable"));
    mocks.capabilities.mockResolvedValue({ passkeys: true });
    mocks.passkeysAvailable.mockReturnValue(true);
    document.body.replaceChildren();
    vi.spyOn(console, "error").mockImplementation(() => {});
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("offers a passkey first when the server and the browser both support it", async () => {
    await mountLogin();

    const buttons = [...document.querySelectorAll("main button")].map((b) => b.textContent?.trim());
    expect(buttons[0]).toBe("Use a passkey");
  });

  it.each([
    ["the server has passkeys off", () => mocks.capabilities.mockResolvedValue({ passkeys: false })],
    ["the browser cannot do passkeys here", () => mocks.passkeysAvailable.mockReturnValue(false)],
    ["the capabilities request fails", () => mocks.capabilities.mockRejectedValue(new Error("down"))],
  ])("hides the passkey button when %s", async (_, arrange) => {
    arrange();

    await mountLogin();

    expect(passkeyButton()).toBeUndefined();
  });

  it("sends a fresh server to onboarding", async () => {
    mocks.canOnboard.mockResolvedValue(true);

    await mountLogin();

    expect(mocks.push).toHaveBeenCalledWith({ name: "Onboard" });
  });

  it("signs in with the passkey and remembers who signed in", async () => {
    mocks.signInWithPasskey.mockResolvedValue("admin");
    await mountLogin();

    passkeyButton()?.click();
    await flushPromises();

    expect(useAuthStore().loggedInUser).toBe("admin");
    expect(mocks.push).toHaveBeenCalledWith("/");
  });

  it("ignores a second press while the passkey prompt is open", async () => {
    mocks.signInWithPasskey.mockReturnValue(new Promise(() => {}));
    await mountLogin();
    const button = passkeyButton();

    button?.click();
    button?.click();
    await flushPromises();

    expect(button?.disabled).toBe(false);
    expect(button?.getAttribute("aria-disabled")).toBe("true");
    expect(mocks.signInWithPasskey).toHaveBeenCalledTimes(1);
  });

  it("shows why a passkey prompt failed and stays on the page", async () => {
    mocks.signInWithPasskey.mockRejectedValue(
      new PasskeyPromptError("The passkey prompt was cancelled or timed out."),
    );
    await mountLogin();

    passkeyButton()?.click();
    await flushPromises();

    expect(alertText()).toContain("The passkey prompt was cancelled or timed out.");
    expect(mocks.push).not.toHaveBeenCalled();
  });

  it("shows the server's rate limit message for passkeys too", async () => {
    mocks.signInWithPasskey.mockRejectedValue(
      new ApiError("Too many failed attempts. Try again in 12 minutes.", 429),
    );
    await mountLogin();

    passkeyButton()?.click();
    await flushPromises();

    expect(alertText()).toContain("Too many failed attempts. Try again in 12 minutes.");
  });

  it("labels the fields for password managers", async () => {
    await mountLogin();

    expect(field("Username").autocomplete).toBe("username");
    expect(field("Password").autocomplete).toBe("current-password");
    expect(field("Password").type).toBe("password");
  });

  it("asks for both fields before signing in and focuses the first", async () => {
    await mountLogin();

    await submit();

    expect(mocks.login).not.toHaveBeenCalled();
    expect(describedText(field("Username"))).toContain("Enter your username.");
    expect(describedText(field("Password"))).toContain("Enter your password.");
    expect(document.activeElement).toBe(field("Username"));
  });

  it("signs in with the password and goes to the app", async () => {
    mocks.login.mockResolvedValue(undefined);
    await mountLogin();
    await type("Username", "admin");
    await type("Password", "right-password-1");

    await submit();

    expect(mocks.login).toHaveBeenCalledWith("admin", "right-password-1");
    expect(useAuthStore().loggedInUser).toBe("admin");
    expect(mocks.push).toHaveBeenCalledWith("/");
  });

  it("sends the username exactly as typed, spaces included", async () => {
    mocks.login.mockResolvedValue(undefined);
    await mountLogin();
    await type("Username", " admin ");
    await type("Password", "right-password-1");

    await submit();

    expect(mocks.login).toHaveBeenCalledWith(" admin ", "right-password-1");
  });

  it("asks for a username made only of spaces", async () => {
    await mountLogin();
    await type("Username", "   ");
    await type("Password", "right-password-1");

    await submit();

    expect(mocks.login).not.toHaveBeenCalled();
    expect(describedText(field("Username"))).toContain("Enter your username.");
  });

  it("says when the username or password is wrong and keeps the user here", async () => {
    mocks.login.mockRejectedValue(new ApiError("unauthorized", 401));
    await mountLogin();
    await type("Username", "admin");
    await type("Password", "wrong-password");

    await submit();

    expect(alertText()).toBe("Sign in failed. Please check your username and password.");
    expect(mocks.push).not.toHaveBeenCalled();
  });

  it("puts focus on the password with its text selected after a failed sign in", async () => {
    mocks.login.mockRejectedValue(new ApiError("unauthorized", 401));
    await mountLogin();
    await type("Username", "admin");
    await type("Password", "wrong-password");

    await submit();

    const password = field("Password");
    expect(document.activeElement).toBe(password);
    expect(password.selectionStart).toBe(0);
    expect(password.selectionEnd).toBe("wrong-password".length);
    expect(alertText()).toContain("Sign in failed.");
  });

  it("shows the server's rate limit message", async () => {
    mocks.login.mockRejectedValue(new ApiError("Too many failed attempts. Try again in 12 minutes.", 429));
    await mountLogin();
    await type("Username", "admin");
    await type("Password", "wrong-password");

    await submit();

    expect(alertText()).toBe("Too many failed attempts. Try again in 12 minutes.");
  });

  it("ignores a second submit while signing in and keeps the button focusable", async () => {
    mocks.login.mockReturnValue(new Promise(() => {}));
    await mountLogin();
    await type("Username", "admin");
    await type("Password", "right-password-1");

    await submit();
    await submit();

    expect(mocks.login).toHaveBeenCalledTimes(1);
    const button = findButton(/^Sign(ing)? in/);
    expect(button.disabled).toBe(false);
    expect(button.getAttribute("aria-disabled")).toBe("true");
  });

  it("reveals the password on request", async () => {
    await mountLogin();

    findButton("Show password").click();
    await flushPromises();

    expect(field("Password").type).toBe("text");
  });

  it("explains how to reset a forgotten password", async () => {
    await mountLogin();

    expect(bodyText()).toContain("Forgot the password? Run syncyomi reset-password on the server.");
  });
});
