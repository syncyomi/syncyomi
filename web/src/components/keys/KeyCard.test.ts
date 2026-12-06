import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { reactive } from "vue";
import { bodyText, dialog, findButton, isDialogOpen, mountWithToaster } from "./testHarness";

const { apikeys, sync } = vi.hoisted(() => {
  window.APP = { baseUrl: "/" };
  return {
  apikeys: { delete: vi.fn() },
  sync: {
    status: vi.fn(),
    devices: vi.fn(),
    history: vi.fn(),
    restore: vi.fn(),
    deleteDevice: vi.fn(),
    downloadHistoryUrl: vi.fn(() => "/download"),
  },
  };
});

vi.mock("@/api/APIClient", () => ({ APIClient: { apikeys, sync } }));

import KeyCard from "./KeyCard.vue";

const KEY = "0123456789abcdef0123456789ab3f9a";

const syncedStatus = (extra: Partial<SyncStatus> = {}): SyncStatus => ({
  last_synced_at: new Date(Date.now() - 2 * 60_000).toISOString(),
  last_event_at: new Date(Date.now() - 2 * 60_000).toISOString(),
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_device: "Pixel 9",
  last_message: "",
  last_protocol: "v2",
  data_size: 1024,
  data_updated_at: null,
  seq: 4,
  history_limit: 10,
  payload_interval_seconds: 900,
  payload_due_at: null,
  ...extra,
});

const mountCard = async (expanded = false) => {
  const props = reactive({
    apiKey: { name: "phone", key: KEY, scopes: [], created_at: new Date() },
    expanded,
    "onUpdate:expanded": vi.fn((next: boolean) => {
      props.expanded = next;
    }),
  });
  const mounted = mountWithToaster(KeyCard, props);
  await flushPromises();
  return { ...mounted, props };
};

const openMenu = async () => {
  findButton("More actions for phone").focus();
  findButton("More actions for phone").dispatchEvent(
    new KeyboardEvent("keydown", { key: "Enter", bubbles: true }),
  );
  await flushPromises();
};

const menuItem = (name: string): HTMLElement => {
  const item = [...document.querySelectorAll<HTMLElement>("[role='menuitem']")].find(
    (candidate) => candidate.textContent?.trim() === name,
  );
  if (!item) throw new Error(`No menu item ${name}`);
  return item;
};

describe("KeyCard", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(sync).forEach((mock) => mock.mockReset());
    apikeys.delete.mockReset();
    sync.status.mockResolvedValue(syncedStatus());
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([]);
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("names the key and says when and where it last synced", async () => {
    await mountCard();

    expect(document.querySelector("h2")?.textContent?.trim()).toBe("phone");
    expect(bodyText()).toContain("In sync");
    expect(bodyText()).toMatch(/Last synced\s*2 minutes ago\s*from Pixel 9/);
  });

  it.each([
    [{ last_status: "running" as const }, "Syncing"],
    [{ last_status: "cancelled" as const }, "Last sync cancelled"],
  ])("labels the key from its last status %#", async (extra, label) => {
    sync.status.mockResolvedValue(syncedStatus(extra));

    await mountCard();

    expect(bodyText()).toContain(label);
  });

  it("says a sync failed and shows the device's message", async () => {
    sync.status.mockResolvedValue(
      syncedStatus({
        last_status: "error",
        last_device: "Kindle",
        last_message: "The upload was bigger than this server accepts.",
      }),
    );

    await mountCard();

    expect(bodyText()).toContain("Last sync failed");
    expect(bodyText()).toMatch(/Kindle tried\s*2 minutes ago/);
    expect(bodyText()).toContain("The upload was bigger than this server accepts.");
  });

  it("says a key with no sync yet is not used", async () => {
    sync.status.mockRejectedValue(new Error("404"));

    await mountCard();

    expect(bodyText()).toContain("Not used yet");
    expect(bodyText()).toContain("Add this key in the app's sync settings, or scan its QR code, to start.");
  });

  it("masks the key until it is revealed from the menu", async () => {
    await mountCard();
    expect(bodyText()).toContain("•••• •••• •••• 3f9a");
    expect(bodyText()).not.toContain(KEY);

    await openMenu();
    menuItem("Show key").click();
    await flushPromises();
    expect(bodyText()).toContain(KEY);

    await openMenu();
    menuItem("Hide key").click();
    await flushPromises();
    expect(bodyText()).not.toContain(KEY);
  });

  it("copies the whole key and says it did", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
    await mountCard();

    findButton(/^Copy/).click();
    await flushPromises();

    expect(writeText).toHaveBeenCalledWith(KEY);
    expect(findButton(/^Copied/).textContent).toContain("Copied");
    expect(
      [...document.querySelectorAll("[role='status']")].some((s) => s.textContent === "Copied"),
    ).toBe(true);
  });

  it("says so when the key cannot be copied", async () => {
    vi.stubGlobal("navigator", {
      ...navigator,
      clipboard: { writeText: vi.fn().mockRejectedValue(new Error("denied")) },
    });
    await mountCard();

    findButton(/^Copy/).click();
    await flushPromises();

    await vi.waitFor(() => expect(bodyText()).toContain("Could not copy."));
  });

  it("shows the key as a QR code with the values to type", async () => {
    await mountCard();

    findButton("QR code").click();
    await flushPromises();

    expect(dialog().textContent).toContain('Connect a device to "phone"');
    expect(dialog().querySelector("svg")).not.toBeNull();
    expect(dialog().textContent).toContain(window.location.origin);
    expect(dialog().textContent).toContain(KEY);
  });

  it("deletes the key after confirmation", async () => {
    apikeys.delete.mockResolvedValue(undefined);
    await mountCard();

    await openMenu();
    menuItem("Delete key").click();
    await flushPromises();
    expect(dialog().textContent).toContain('Delete the key "phone"?');
    findButton("Delete key", dialog()).click();
    await flushPromises();

    expect(apikeys.delete).toHaveBeenCalledWith(KEY);
    await vi.waitFor(() => expect(bodyText()).toContain('API key "phone" deleted'));
  });

  it("keeps the key when delete is cancelled and returns focus to the menu button", async () => {
    await mountCard();

    await openMenu();
    menuItem("Delete key").click();
    await flushPromises();
    findButton("Cancel", dialog()).click();
    await flushPromises();

    expect(apikeys.delete).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
    await vi.waitFor(() =>
      expect(document.activeElement).toBe(findButton("More actions for phone")),
    );
  });

  it("says so when a delete fails", async () => {
    apikeys.delete.mockRejectedValue(new Error("boom"));
    await mountCard();

    await openMenu();
    menuItem("Delete key").click();
    await flushPromises();
    findButton("Delete key", dialog()).click();
    await flushPromises();

    await vi.waitFor(() => expect(bodyText()).toContain("Could not delete the key. Try again."));
  });

  it("discloses the details only when expanded and loads them only then", async () => {
    const { props } = await mountCard(false);
    const toggle = findButton("Show details");
    const region = document.getElementById(toggle.getAttribute("aria-controls") ?? "");

    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(region?.hidden).toBe(true);
    expect(sync.devices).not.toHaveBeenCalled();
    expect(sync.history).not.toHaveBeenCalled();

    toggle.click();
    await flushPromises();

    expect(props["onUpdate:expanded"]).toHaveBeenCalledWith(true);
    expect(findButton("Hide details").getAttribute("aria-expanded")).toBe("true");
    expect(region?.hidden).toBe(false);
    expect(region?.textContent).toContain("Devices");
    expect(sync.devices).toHaveBeenCalledWith(KEY);
  });
});
