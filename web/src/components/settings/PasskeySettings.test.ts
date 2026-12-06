import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia, setActivePinia } from "pinia";
import { ApiError } from "@/api/ApiError";
import { useAuthStore } from "@/store/auth/authStore";
import { PasskeyPromptError } from "@/utils/passkeyErrors";
import { bodyText, dialog, findButton, isDialogOpen, mountWithProviders } from "@/test/mountWithProviders";

const mocks = vi.hoisted(() => ({
  capabilities: vi.fn(),
  list: vi.fn(),
  remove: vi.fn(),
  addPasskey: vi.fn(),
  passkeysAvailable: vi.fn(),
}));
vi.mock("@/api/APIClient", () => ({
  APIClient: {
    auth: { capabilities: mocks.capabilities },
    passkeys: { list: mocks.list, delete: mocks.remove },
  },
}));
vi.mock("@/utils/passkeys", () => ({
  addPasskey: mocks.addPasskey,
  passkeysAvailable: mocks.passkeysAvailable,
}));

import PasskeySettings from "./PasskeySettings.vue";

const laptop: Passkey = {
  id: 1,
  name: "Laptop",
  created_at: "2026-01-02T03:04:05Z",
  last_used_at: null,
};

const mountSettings = async () => {
  const pinia = createPinia();
  setActivePinia(pinia);
  useAuthStore().login("admin");
  const mounted = mountWithProviders(PasskeySettings, {}, new QueryClient(), pinia);
  await flushPromises();
  return mounted;
};

const field = (label: string): HTMLInputElement => {
  const element = [...dialog().querySelectorAll("label")].find(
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

const openAdd = async () => {
  findButton("Add a passkey").click();
  await flushPromises();
};

const type = async (label: string, value: string) => {
  field(label).value = value;
  field(label).dispatchEvent(new Event("input"));
  await flushPromises();
};

const submitAdd = async () => {
  findButton("Add passkey", dialog()).click();
  await flushPromises();
};

const fillAndAdd = async (name: string, password: string) => {
  await openAdd();
  await type("Passkey name", name);
  await type("Password to confirm", password);
  await submitAdd();
};

const askToRemove = async (name: string) => {
  findButton(`Remove passkey ${name}`).click();
  await flushPromises();
};

describe("PasskeySettings", () => {
  beforeEach(() => {
    Object.values(mocks).forEach((mock) => mock.mockReset());
    mocks.capabilities.mockResolvedValue({ passkeys: true });
    mocks.passkeysAvailable.mockReturnValue(true);
    mocks.list.mockResolvedValue([laptop]);
    document.body.replaceChildren();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("lists the passkeys with when they were added and used", async () => {
    mocks.list.mockResolvedValue([
      laptop,
      { ...laptop, id: 2, name: "Phone", last_used_at: "2026-02-03T04:05:06Z" },
    ]);

    await mountSettings();

    const rows = [...document.querySelectorAll("li")].map((li) => li.textContent ?? "");
    expect(rows[0]).toContain("Laptop");
    expect(rows[0]).toContain("never used");
    expect(rows[1]).toContain("Phone");
    expect(rows[1]).toContain("last used");
  });

  it("says there are none yet", async () => {
    mocks.list.mockResolvedValue([]);

    await mountSettings();

    expect(bodyText()).toContain("No passkeys yet.");
  });

  it("explains that passkeys are off on the server and offers no way to add one", async () => {
    mocks.capabilities.mockResolvedValue({ passkeys: false });

    await mountSettings();

    expect(bodyText()).toContain("webauthnOrigin");
    expect(bodyText()).toContain("https domain name");
    expect(bodyText()).toContain("IP address");
    expect(() => findButton("Add a passkey")).toThrow();
    expect(mocks.list).not.toHaveBeenCalled();
  });

  it("explains that the page needs a secure address, but still lists passkeys", async () => {
    mocks.passkeysAvailable.mockReturnValue(false);

    await mountSettings();

    expect(bodyText()).toContain("https");
    expect(bodyText()).toContain("Laptop");
    expect(() => findButton("Add a passkey")).toThrow();
  });

  it("asks for a name and the password and focuses the first field that needs one", async () => {
    await mountSettings();
    await openAdd();

    await submitAdd();
    expect(mocks.addPasskey).not.toHaveBeenCalled();
    expect(describedText(field("Passkey name"))).toContain("Enter a name for the passkey.");
    expect(document.activeElement).toBe(field("Passkey name"));

    await type("Passkey name", "Phone");
    await submitAdd();
    expect(describedText(field("Password to confirm"))).toContain("Enter your password.");
    expect(document.activeElement).toBe(field("Password to confirm"));
  });

  it("rejects a name longer than 64 characters", async () => {
    await mountSettings();
    await openAdd();

    await type("Passkey name", "x".repeat(65));
    await type("Password to confirm", "right-password-1");
    await submitAdd();

    expect(mocks.addPasskey).not.toHaveBeenCalled();
    expect(describedText(field("Passkey name"))).toContain("Use at most 64 characters.");
  });

  it("keeps the signed in username in the form so password managers can pair the password", async () => {
    await mountSettings();
    await openAdd();

    const username = dialog().querySelector<HTMLInputElement>('input[autocomplete="username"]');
    expect(username?.value).toBe("admin");
    expect(username?.readOnly).toBe(true);
    expect(field("Password to confirm").autocomplete).toBe("current-password");
  });

  it("accepts a long name made of multi-unit characters", async () => {
    mocks.addPasskey.mockResolvedValue({ ...laptop, id: 2 });
    await mountSettings();
    const name = "😀".repeat(40);

    await fillAndAdd(`  ${name}  `, "right-password-1");

    expect(mocks.addPasskey).toHaveBeenCalledWith(name, "right-password-1");
  });

  it("adds a passkey, closes the form, refreshes the list and says so", async () => {
    mocks.addPasskey.mockResolvedValue({ ...laptop, id: 2, name: "Phone" });
    await mountSettings();

    await fillAndAdd("Phone", "right-password-1");

    expect(mocks.addPasskey).toHaveBeenCalledWith("Phone", "right-password-1");
    expect(mocks.list).toHaveBeenCalledTimes(2);
    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
    expect(bodyText()).toContain("Passkey added.");

    await openAdd();
    expect(field("Passkey name").value).toBe("");
    expect(field("Password to confirm").value).toBe("");
  });

  it("refreshes the list after a failed add, for example at the limit", async () => {
    mocks.addPasskey.mockRejectedValue(new ApiError("The passkey limit is reached\n", 409));
    await mountSettings();

    await fillAndAdd("Phone", "right-password-1");

    expect(mocks.list).toHaveBeenCalledTimes(2);
  });

  it.each([
    ["an HTML error page from a proxy", new ApiError("<html><body>502</body></html>", 502), "Could not add the passkey. Try again."],
    ["a network failure", new TypeError("Failed to fetch"), "Could not reach the server"],
    ["a wrong password", new Error("Current password is incorrect\n"), "Current password is incorrect"],
  ])("explains %s next to the form", async (_case, error, message) => {
    mocks.addPasskey.mockRejectedValue(error);
    await mountSettings();

    await fillAndAdd("Phone", "right-password-1");

    expect(isDialogOpen()).toBe(true);
    expect(dialog().querySelector("[role='alert']")?.textContent).toContain(message);
  });

  it("keeps the name but clears the password when the prompt is cancelled", async () => {
    mocks.addPasskey.mockRejectedValue(
      new PasskeyPromptError("The passkey prompt was cancelled or timed out."),
    );
    await mountSettings();

    await fillAndAdd("Phone", "right-password-1");

    expect(dialog().textContent).toContain("The passkey prompt was cancelled or timed out.");
    expect(field("Passkey name").value).toBe("Phone");
    expect(field("Password to confirm").value).toBe("");
    expect(field("Password to confirm").getAttribute("aria-invalid")).toBeNull();
  });

  it("says when the sign-in methods cannot be loaded", async () => {
    mocks.capabilities.mockRejectedValue(new TypeError("Failed to fetch"));

    await mountSettings();

    expect(bodyText()).toContain("Could not load your passkeys");
    expect(() => findButton("Add a passkey")).toThrow();
  });

  it("says when the passkey list cannot be loaded", async () => {
    mocks.list.mockRejectedValue(new TypeError("Failed to fetch"));

    await mountSettings();

    expect(bodyText()).toContain("Could not load your passkeys");
    expect(() => findButton("Add a passkey")).toThrow();
  });

  it("removes a passkey only after confirmation and moves focus on", async () => {
    mocks.list.mockResolvedValue([laptop, { ...laptop, id: 2, name: "Phone" }]);
    mocks.remove.mockResolvedValue(undefined);
    await mountSettings();

    await askToRemove("Laptop");
    expect(mocks.remove).not.toHaveBeenCalled();
    expect(dialog().textContent).toContain("Remove Laptop?");
    mocks.list.mockResolvedValue([{ ...laptop, id: 2, name: "Phone" }]);
    findButton("Remove passkey", dialog()).click();
    await flushPromises();

    expect(mocks.remove).toHaveBeenCalledWith(1);
    expect(mocks.list).toHaveBeenCalledTimes(2);
    expect(bodyText()).toContain("Passkey removed.");
    await vi.waitFor(() => expect(document.activeElement).toBe(findButton("Remove passkey Phone")));
  });

  it("moves focus to the add button after the last passkey is removed", async () => {
    mocks.remove.mockResolvedValue(undefined);
    await mountSettings();

    await askToRemove("Laptop");
    mocks.list.mockResolvedValue([]);
    findButton("Remove passkey", dialog()).click();
    await flushPromises();

    await vi.waitFor(() => expect(document.activeElement).toBe(findButton("Add a passkey")));
  });

  it("refreshes the list and explains a removal that failed", async () => {
    mocks.remove.mockRejectedValue(new ApiError("404 page not found\n", 404));
    await mountSettings();

    await askToRemove("Laptop");
    findButton("Remove passkey", dialog()).click();
    await flushPromises();

    expect(mocks.list).toHaveBeenCalledTimes(2);
    expect(document.querySelector("[role='alert']")?.textContent).toContain("404 page not found");
  });

  it("stops offering to add passkeys at the limit", async () => {
    mocks.list.mockResolvedValue(
      Array.from({ length: 10 }, (_, i) => ({ ...laptop, id: i + 1, name: `Key ${i + 1}` })),
    );

    await mountSettings();

    expect(bodyText()).toContain("limit");
    expect(() => findButton("Add a passkey")).toThrow();
  });
});
