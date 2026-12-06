import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia, setActivePinia } from "pinia";
import { ApiError } from "@/api/ApiError";
import { useAuthStore } from "@/store/auth/authStore";
import { installFakeCredentialStore } from "@/test/fakeCredentialStore";
import { bodyText, mountWithProviders } from "@/test/mountWithProviders";

const { onboardMock, loginMock, pushMock } = vi.hoisted(() => ({
  onboardMock: vi.fn(),
  loginMock: vi.fn(),
  pushMock: vi.fn(),
}));
vi.mock("@/api/APIClient", () => ({
  APIClient: { auth: { onboard: onboardMock, login: loginMock } },
}));
vi.mock("vue-router", () => ({ useRouter: () => ({ push: pushMock }) }));

import OnBoard from "./OnBoard.vue";

const mountOnboard = async () => {
  const pinia = createPinia();
  setActivePinia(pinia);
  const mounted = mountWithProviders(OnBoard, {}, new QueryClient(), pinia);
  await flushPromises();
  return mounted;
};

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

const fillAndSubmit = async (password: string, repeat = password, username = "admin") => {
  await type("Username", username);
  await type("Password", password);
  await type("Repeat password", repeat);
  document.querySelector("form")?.dispatchEvent(new Event("submit", { cancelable: true }));
  await flushPromises();
};

describe("OnBoard", () => {
  beforeEach(() => {
    onboardMock.mockReset().mockResolvedValue(undefined);
    loginMock.mockReset().mockResolvedValue(undefined);
    pushMock.mockReset();
    document.body.replaceChildren();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("labels the fields for password managers", async () => {
    await mountOnboard();

    expect(field("Username").autocomplete).toBe("username");
    expect(field("Password").autocomplete).toBe("new-password");
    expect(field("Repeat password").autocomplete).toBe("new-password");
  });

  it("tells password generators the length rules on the new password fields only", async () => {
    await mountOnboard();

    for (const label of ["Password", "Repeat password"]) {
      expect(field(label).getAttribute("passwordrules")).toBe("minlength: 8; maxlength: 128;");
      expect(field(label).getAttribute("minlength")).toBe("8");
    }
    expect(field("Username").hasAttribute("passwordrules")).toBe(false);
    expect(field("Username").hasAttribute("minlength")).toBe(false);
  });

  it("asks for a username and focuses it", async () => {
    await mountOnboard();

    await fillAndSubmit("12345678", "12345678", "");

    expect(onboardMock).not.toHaveBeenCalled();
    expect(describedText(field("Username"))).toContain("Choose a username.");
    expect(document.activeElement).toBe(field("Username"));
  });

  it.each([" admin", "admin ", " admin "])(
    "rejects the username %j instead of changing it",
    async (username) => {
      await mountOnboard();

      await fillAndSubmit("12345678", "12345678", username);

      expect(onboardMock).not.toHaveBeenCalled();
      expect(field("Username").value).toBe(username);
      expect(describedText(field("Username"))).toContain(
        "Remove the space at the start or end of the username.",
      );
      expect(document.activeElement).toBe(field("Username"));
    },
  );

  it("keeps spaces inside the username", async () => {
    await mountOnboard();

    await fillAndSubmit("12345678", "12345678", "ad min");

    expect(onboardMock).toHaveBeenCalledWith("ad min", "12345678");
  });

  it("shows the server's password policy message", async () => {
    onboardMock.mockRejectedValue(new ApiError("Password must be at least 8 characters\n", 400));
    await mountOnboard();

    await fillAndSubmit("12345678");

    expect(document.querySelector("[role='alert']")?.textContent?.trim()).toBe(
      "Password must be at least 8 characters",
    );
    expect(pushMock).not.toHaveBeenCalled();
  });

  it("rejects a password of 7 characters next to the field", async () => {
    await mountOnboard();

    await fillAndSubmit("1234567");

    expect(onboardMock).not.toHaveBeenCalled();
    expect(describedText(field("Password"))).toContain("Use at least 8 characters.");
  });

  it("rejects a password over 1024 bytes", async () => {
    await mountOnboard();

    await fillAndSubmit("a".repeat(1025));

    expect(onboardMock).not.toHaveBeenCalled();
    expect(describedText(field("Password"))).toContain("Use at most 1024 bytes.");
  });

  it("rejects a repeat that does not match", async () => {
    await mountOnboard();

    await fillAndSubmit("12345678", "12345679");

    expect(onboardMock).not.toHaveBeenCalled();
    expect(describedText(field("Repeat password"))).toContain("Passwords must match.");
  });

  it("creates the account, signs in and goes to the app", async () => {
    await mountOnboard();

    await fillAndSubmit("12345678");

    expect(onboardMock).toHaveBeenCalledWith("admin", "12345678");
    expect(loginMock).toHaveBeenCalledWith("admin", "12345678");
    expect(useAuthStore().loggedInUser).toBe("admin");
    expect(pushMock).toHaveBeenCalledWith("/");
  });

  it("asks the browser to save the new password once the account exists", async () => {
    const { store, created } = installFakeCredentialStore();
    await mountOnboard();

    await fillAndSubmit("12345678", "12345678", "ad min");

    expect(store).toHaveBeenCalledTimes(1);
    expect(created[0]).toMatchObject({ id: "ad min", password: "12345678", name: "ad min" });
  });

  it("does not ask the browser to save anything when the account cannot be created", async () => {
    const { store } = installFakeCredentialStore();
    onboardMock.mockRejectedValue(new ApiError("Password must be at least 8 characters\n", 400));
    await mountOnboard();

    await fillAndSubmit("12345678");

    expect(store).not.toHaveBeenCalled();
  });

  it("does not ask the browser to save anything when the form is invalid", async () => {
    const { store } = installFakeCredentialStore();
    await mountOnboard();

    await fillAndSubmit("1234567");

    expect(store).not.toHaveBeenCalled();
  });

  it("still creates the account in a browser without PasswordCredential", async () => {
    vi.stubGlobal("PasswordCredential", undefined);
    await mountOnboard();

    await fillAndSubmit("12345678");

    expect(pushMock).toHaveBeenCalledWith("/");
  });

  it("still signs in when the browser refuses to store the password", async () => {
    installFakeCredentialStore({ store: () => Promise.reject(new DOMException("refused", "NotAllowedError")) });
    await mountOnboard();

    await fillAndSubmit("12345678");

    expect(loginMock).toHaveBeenCalledWith("admin", "12345678");
    expect(pushMock).toHaveBeenCalledWith("/");
    expect(document.querySelector("[role='alert']")).toBeNull();
  });

  it("shows the server's busy message instead of the cookie hint", async () => {
    onboardMock.mockRejectedValue(new ApiError("Server busy, try again shortly", 503));
    await mountOnboard();

    await fillAndSubmit("12345678");

    expect(document.querySelector("[role='alert']")?.textContent).toContain("Server busy, try again shortly");
    expect(bodyText()).not.toContain("cookies");
  });

  it("shows how strong the password is", async () => {
    await mountOnboard();

    await type("Password", "Tr0ub4dor&3-horse-staple");

    expect(describedText(field("Password"))).toContain("Strong.");
  });
});
