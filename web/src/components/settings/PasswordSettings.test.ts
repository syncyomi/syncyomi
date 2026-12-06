import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia, setActivePinia } from "pinia";
import { ApiError } from "@/api/ApiError";
import { useAuthStore } from "@/store/auth/authStore";
import { installFakeCredentialStore } from "@/test/fakeCredentialStore";
import { bodyText, findButton, mountWithProviders } from "@/test/mountWithProviders";

const { changePasswordMock, capabilitiesMock, listPasskeysMock } = vi.hoisted(() => ({
  changePasswordMock: vi.fn(),
  capabilitiesMock: vi.fn(),
  listPasskeysMock: vi.fn(),
}));
vi.mock("@/api/APIClient", () => ({
  APIClient: {
    auth: { changePassword: changePasswordMock, capabilities: capabilitiesMock },
    passkeys: { list: listPasskeysMock },
  },
}));

import PasswordSettings from "./PasswordSettings.vue";

const CURRENT = "current-pass-1";
const NEXT = "next-pass-2345";

const mountForm = async () => {
  const pinia = createPinia();
  setActivePinia(pinia);
  useAuthStore().login("admin");
  const mounted = mountWithProviders(PasswordSettings, {}, new QueryClient(), pinia);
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

const fill = async (values: { current?: string; next?: string; confirm?: string }) => {
  if (values.current !== undefined) await type("Current password", values.current);
  if (values.next !== undefined) await type("New password", values.next);
  if (values.confirm !== undefined) await type("Repeat new password", values.confirm);
};

const submit = async () => {
  document.querySelector("form")?.dispatchEvent(new Event("submit", { cancelable: true }));
  await flushPromises();
};

const buttonRowMessage = (role: "status" | "alert"): string =>
  findButton(/^Chang/).parentElement?.querySelector(`[role='${role}']`)?.textContent?.trim() ?? "";

describe("PasswordSettings", () => {
  beforeEach(() => {
    changePasswordMock.mockReset();
    capabilitiesMock.mockReset();
    listPasskeysMock.mockReset();
    capabilitiesMock.mockResolvedValue({ passkeys: false });
    document.body.replaceChildren();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("keeps the signed in username in the form so password managers can pair it", async () => {
    await mountForm();

    const username = document.querySelector<HTMLInputElement>('input[autocomplete="username"]');
    expect(username?.value).toBe("admin");
    expect(username?.readOnly).toBe(true);
    expect(bodyText()).toContain("Signed in as admin. Changing it signs out your other browsers.");
  });

  it("labels every password field with the right autocomplete", async () => {
    await mountForm();

    expect(field("Current password").autocomplete).toBe("current-password");
    expect(field("New password").autocomplete).toBe("new-password");
    expect(field("Repeat new password").autocomplete).toBe("new-password");
  });

  it("tells password generators the length rules on the new password fields only", async () => {
    await mountForm();

    for (const label of ["New password", "Repeat new password"]) {
      expect(field(label).getAttribute("passwordrules")).toBe("minlength: 8; maxlength: 128;");
      expect(field(label).getAttribute("minlength")).toBe("8");
    }
    const current = field("Current password");
    expect(current.hasAttribute("passwordrules")).toBe(false);
    expect(current.hasAttribute("minlength")).toBe(false);
    const username = document.querySelector<HTMLInputElement>('input[autocomplete="username"]');
    expect(username?.hasAttribute("passwordrules")).toBe(false);
  });

  it("names each missing field next to it and focuses the first", async () => {
    await mountForm();

    await submit();

    expect(changePasswordMock).not.toHaveBeenCalled();
    expect(field("Current password").getAttribute("aria-invalid")).toBe("true");
    expect(describedText(field("Current password"))).toContain("Enter your current password.");
    expect(describedText(field("New password"))).toContain("Enter a new password.");
    expect(document.activeElement).toBe(field("Current password"));
  });

  it.each([
    ["shorter than 8 characters", "short", "Use at least 8 characters."],
    ["longer than 1024 bytes", "a".repeat(1025), "Use at most 1024 bytes."],
    ["4 emoji, counted as characters", "😀😀😀😀", "Use at least 8 characters."],
    ["equal to the current one", CURRENT, "Choose a password different from the current password."],
  ])("rejects a new password %s", async (_case, next, message) => {
    await mountForm();
    await fill({ current: CURRENT, next, confirm: next });

    await submit();

    expect(changePasswordMock).not.toHaveBeenCalled();
    expect(describedText(field("New password"))).toContain(message);
  });

  it("rejects a repeat that does not match", async () => {
    await mountForm();
    await fill({ current: CURRENT, next: NEXT, confirm: `${NEXT}x` });

    await submit();

    expect(changePasswordMock).not.toHaveBeenCalled();
    expect(describedText(field("Repeat new password"))).toContain("Passwords must match.");
  });

  it("keeps the empty announcement region in the button row instead of a blank row of its own", async () => {
    await mountForm();

    const region = findButton("Change password").parentElement?.querySelector("[role='status']");

    expect(region).not.toBeNull();
    expect(region?.textContent?.trim()).toBe("");
    expect(document.querySelector("[data-password-status]")).toBeNull();
  });

  it("changes the password, says what happened and clears the form", async () => {
    changePasswordMock.mockResolvedValue(undefined);
    await mountForm();
    await fill({ current: CURRENT, next: NEXT, confirm: NEXT });

    await submit();

    expect(changePasswordMock).toHaveBeenCalledWith(CURRENT, NEXT, false);
    expect(buttonRowMessage("status")).toBe("Password changed. Every other signed in browser has been signed out.");
    expect(field("Current password").value).toBe("");
    expect(field("New password").value).toBe("");
    expect(field("Current password").getAttribute("aria-invalid")).toBeNull();
    expect(document.querySelector<HTMLInputElement>('input[autocomplete="username"]')?.value).toBe("admin");
  });

  it("asks the browser to save the new password for the signed in user", async () => {
    const { store, created } = installFakeCredentialStore();
    changePasswordMock.mockResolvedValue(undefined);
    await mountForm();
    await fill({ current: CURRENT, next: NEXT, confirm: NEXT });

    await submit();

    expect(store).toHaveBeenCalledTimes(1);
    expect(created[0]).toMatchObject({ id: "admin", password: NEXT, name: "admin" });
  });

  it("does not ask the browser to save anything when the change fails", async () => {
    const { store } = installFakeCredentialStore();
    changePasswordMock.mockRejectedValue(new Error("Current password is incorrect\n"));
    await mountForm();
    await fill({ current: CURRENT, next: NEXT, confirm: NEXT });

    await submit();

    expect(store).not.toHaveBeenCalled();
  });

  it("does not ask the browser to save anything when the form is invalid", async () => {
    const { store } = installFakeCredentialStore();
    await mountForm();
    await fill({ current: CURRENT, next: "short", confirm: "short" });

    await submit();

    expect(store).not.toHaveBeenCalled();
  });

  it("still reports success in a browser without PasswordCredential", async () => {
    vi.stubGlobal("PasswordCredential", undefined);
    changePasswordMock.mockResolvedValue(undefined);
    await mountForm();
    await fill({ current: CURRENT, next: NEXT, confirm: NEXT });

    await submit();

    expect(buttonRowMessage("status")).toContain("Password changed.");
  });

  it("still reports success and clears the form when the browser refuses to store the password", async () => {
    installFakeCredentialStore({ store: () => Promise.reject(new DOMException("refused", "NotAllowedError")) });
    changePasswordMock.mockResolvedValue(undefined);
    await mountForm();
    await fill({ current: CURRENT, next: NEXT, confirm: NEXT });

    await submit();

    expect(buttonRowMessage("status")).toContain("Password changed.");
    expect(field("Current password").value).toBe("");
    expect(field("New password").value).toBe("");
    expect(field("Repeat new password").value).toBe("");
  });

  describe("with registered passkeys", () => {
    const withPasskeys = async () => {
      capabilitiesMock.mockResolvedValue({ passkeys: true });
      listPasskeysMock.mockResolvedValue([{ id: 1, name: "Laptop" }]);
      return mountForm();
    };
    const removeBox = () => document.querySelector<HTMLInputElement>('input[name="revoke-passkeys"]');
    const revokeLabel = () =>
      [...document.querySelectorAll("label")].find(
        (candidate) => candidate.textContent?.trim() === "Also remove my passkeys",
      );
    const revokeCheckbox = (): HTMLElement => {
      const box = document.getElementById(revokeLabel()?.htmlFor ?? "");
      if (box?.getAttribute("role") !== "checkbox") throw new Error("No checkbox Also remove my passkeys");
      return box;
    };

    it("offers no passkey option when there are none", async () => {
      capabilitiesMock.mockResolvedValue({ passkeys: true });
      listPasskeysMock.mockResolvedValue([]);

      await mountForm();

      expect(removeBox()).toBeNull();
      expect(revokeLabel()).toBeUndefined();
    });

    it("explains the option in the checkbox's own description", async () => {
      await withPasskeys();

      expect(describedText(revokeCheckbox())).toContain("someone else may have had access");
    });

    it("keeps the passkeys unless asked to remove them", async () => {
      changePasswordMock.mockResolvedValue(undefined);
      await withPasskeys();
      await fill({ current: CURRENT, next: NEXT, confirm: NEXT });

      expect(revokeCheckbox().getAttribute("aria-checked")).toBe("false");
      expect(removeBox()?.checked).toBe(false);
      await submit();

      expect(changePasswordMock).toHaveBeenCalledWith(CURRENT, NEXT, false);
    });

    it("removes the passkeys when the box is ticked, then unticks it", async () => {
      changePasswordMock.mockResolvedValue(undefined);
      await withPasskeys();
      await fill({ current: CURRENT, next: NEXT, confirm: NEXT });
      revokeCheckbox().click();
      await flushPromises();
      expect(revokeCheckbox().getAttribute("aria-checked")).toBe("true");
      expect(removeBox()?.checked).toBe(true);

      await submit();

      expect(changePasswordMock).toHaveBeenCalledWith(CURRENT, NEXT, true);
      expect(buttonRowMessage("status")).toContain("passkeys removed");
      expect(revokeCheckbox().getAttribute("aria-checked")).toBe("false");
      expect(removeBox()?.checked).toBe(false);
    });
  });

  it("does not print an HTML error page from a proxy", async () => {
    changePasswordMock.mockRejectedValue(new ApiError("<html><body>502 Bad Gateway</body></html>", 502));
    await mountForm();
    await fill({ current: CURRENT, next: NEXT, confirm: NEXT });

    await submit();

    expect(buttonRowMessage("alert")).toBe("Could not change the password. Try again.");
  });

  it("shows the server's reason and keeps the form when the current password is wrong", async () => {
    changePasswordMock.mockRejectedValue(new Error("Current password is incorrect\n"));
    await mountForm();
    await fill({ current: CURRENT, next: NEXT, confirm: NEXT });

    await submit();

    expect(buttonRowMessage("alert")).toBe("Current password is incorrect");
    expect(field("New password").value).toBe(NEXT);
  });

  it("explains a network failure instead of showing the raw error", async () => {
    changePasswordMock.mockRejectedValue(new TypeError("Failed to fetch"));
    await mountForm();
    await fill({ current: CURRENT, next: NEXT, confirm: NEXT });

    await submit();

    expect(buttonRowMessage("alert")).toContain("Could not reach the server");
  });

  it("ignores a second submit while the first is in flight and keeps the button focusable", async () => {
    changePasswordMock.mockReturnValue(new Promise(() => {}));
    await mountForm();
    await fill({ current: CURRENT, next: NEXT, confirm: NEXT });

    await submit();
    await submit();

    expect(changePasswordMock).toHaveBeenCalledTimes(1);
    const button = findButton(/^Chang/);
    expect(button.disabled).toBe(false);
    expect(button.getAttribute("aria-disabled")).toBe("true");
  });

  it("reveals and hides a password with an accessible toggle", async () => {
    await mountForm();
    expect(field("New password").type).toBe("password");

    findButton("Show new password").click();
    await flushPromises();

    expect(field("New password").type).toBe("text");
    expect(findButton("Hide new password").type).toBe("button");
  });

  it("shows strength as text and bars and ties the text to the field", async () => {
    await mountForm();

    await fill({ next: "Tr0ub4dor&3-horse-staple" });

    expect(describedText(field("New password"))).toContain("Strong.");
    expect(bodyText()).toContain("Strong.");
  });

  it("only shows the length hint while the new password is empty", async () => {
    await mountForm();
    expect(describedText(field("New password"))).toContain("Use at least 8 characters.");

    await fill({ next: "abcdefghijkl" });

    expect(describedText(field("New password"))).not.toContain("Use at least 8 characters.");
  });
});
