import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { reactive } from "vue";
import Qrcode from "qrcode.vue";
import { QueryClient } from "@tanstack/vue-query";
import { ApiError } from "@/api/ApiError";
import { syncKeys } from "@/api/syncQueries";
import { bodyText, dialog, findButton, isDialogOpen, mountWithProviders } from "@/test/mountWithProviders";

const { apikeys, sync, config } = vi.hoisted(() => {
  window.APP = { baseUrl: "/" };
  return {
    apikeys: { delete: vi.fn() },
    config: { get: vi.fn() },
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

vi.mock("@/api/APIClient", () => ({ APIClient: { apikeys, sync, config } }));

import KeyCard from "./KeyCard.vue";

const KEY = "0123456789abcdef0123456789ab3f9a";
const minutesAgo = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();

const syncedStatus = (extra: Partial<SyncStatus> = {}): SyncStatus => ({
  last_synced_at: minutesAgo(2),
  last_event_at: minutesAgo(2),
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

const renamedKindle: SyncDevice = {
  id: 1,
  device_id: "kindle",
  device_name: "Kindle",
  display_name: "Reading lamp",
  app_name: "",
  app_version: "",
  last_seen: minutesAgo(2),
  last_event: "SYNC_FAILED",
  last_status: "error",
  last_message: "",
  protocol: "v2",
  cursor: 4,
  created_at: minutesAgo(60),
};

const mountCard = async (expanded = false, queryClient = new QueryClient()) => {
  const props = reactive({
    apiKey: { name: "phone", key: KEY, scopes: [], created_at: new Date() },
    expanded,
    "onUpdate:expanded": vi.fn((next: boolean) => {
      props.expanded = next;
    }),
    onDeleted: vi.fn(),
  });
  const mounted = mountWithProviders(KeyCard, props, queryClient);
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

const pill = (): string => document.querySelector("[data-health]")?.textContent?.trim() ?? "";

describe("KeyCard", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(sync).forEach((mock) => mock.mockReset());
    apikeys.delete.mockReset();
    sync.status.mockResolvedValue(syncedStatus());
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([]);
    config.get.mockResolvedValue({ network_addresses: [] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("names the key and says when and where it last synced", async () => {
    await mountCard();

    expect(document.querySelector("h2")?.textContent?.trim()).toBe("phone");
    expect(pill()).toBe("In sync");
    expect(bodyText()).toMatch(/Last synced\s*2 minutes ago\s*from Pixel 9/);
  });

  it("says when a running sync started", async () => {
    sync.status.mockResolvedValue(syncedStatus({ last_status: "running", last_event_at: minutesAgo(2) }));

    await mountCard();

    expect(pill()).toBe("Syncing");
    expect(bodyText()).toMatch(/Sync started\s*2 minutes ago\s*from Pixel 9/);
  });

  it("stops calling a sync running once it has gone quiet for 30 minutes", async () => {
    sync.status.mockResolvedValue(syncedStatus({ last_status: "running", last_event_at: minutesAgo(40) }));

    await mountCard();

    expect(pill()).toBe("Last sync did not finish");
    expect(bodyText()).not.toContain("Syncing");
  });

  it("labels a cancelled sync", async () => {
    sync.status.mockResolvedValue(syncedStatus({ last_status: "cancelled" }));

    await mountCard();

    expect(pill()).toBe("Last sync cancelled");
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

    expect(pill()).toBe("Last sync failed");
    expect(bodyText()).toMatch(/Kindle tried to sync\s*2 minutes ago/);
    expect(bodyText()).toContain("The upload was bigger than this server accepts.");
  });

  it("names the device by the name it was given once the key's devices are loaded", async () => {
    sync.status.mockResolvedValue(
      syncedStatus({
        last_status: "error",
        last_device: "Kindle",
        last_message: "The upload is larger than the server's limit. Raise syncMaxBodySizeMB on the server.",
      }),
    );
    const queryClient = new QueryClient();
    queryClient.setQueryData(syncKeys.devices(KEY), [renamedKindle]);

    await mountCard(false, queryClient);

    const header = document.querySelector("section h2")?.closest("[data-slot='card-header']")?.textContent ?? "";
    expect(header).toMatch(/Reading lamp tried to sync\s*2 minutes ago/);
    expect(header).toContain("Reading lamp's library is too big for the upload size limit");
  });

  it("keeps the reported name while the key's devices are not loaded", async () => {
    sync.status.mockResolvedValue(syncedStatus({ last_device: "Kindle" }));
    sync.devices.mockResolvedValue([renamedKindle]);

    await mountCard(false);

    expect(bodyText()).toMatch(/Last synced\s*2 minutes ago from Kindle/);
    expect(sync.devices).not.toHaveBeenCalled();
  });

  it("says a key the server has no status for is not used yet", async () => {
    sync.status.mockRejectedValue(new ApiError("", 404));

    await mountCard();

    expect(pill()).toBe("Not used yet");
    expect(bodyText()).toContain("Add this key in the app's sync settings, or scan its QR code, to start.");
  });

  it("does not pass a server error off as an unused key", async () => {
    sync.status.mockRejectedValue(new ApiError('{"message":"database is locked"}', 500));

    await mountCard();

    expect(pill()).toBe("Status unavailable");
    expect(bodyText()).toContain("Could not load this key's status. It will retry.");
    expect(bodyText()).not.toContain("Not used yet");
  });

  it("masks the key until it is revealed from the menu", async () => {
    await mountCard();
    expect(bodyText()).toContain("•••• •••• •••• 3f9a");
    expect(bodyText()).toContain("Hidden key ending in 3f9a");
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

  it("keeps the dots of the masked key from screen readers", async () => {
    await mountCard();

    const dots = [...document.querySelectorAll("code [aria-hidden='true']")].map((el) => el.textContent);
    expect(dots.join("")).toContain("••••");
  });

  it("names its buttons after the key", async () => {
    await mountCard();

    expect(findButton("QR code for phone")).toBeTruthy();
    expect(findButton("Show details for phone")).toBeTruthy();
    expect(findButton(/^Copy\sAPI key$/)).toBeTruthy();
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

  it("shows exactly the key as a QR code with a full quiet zone", async () => {
    const { wrapper } = await mountCard();

    findButton("QR code for phone").click();
    await flushPromises();

    expect(dialog().textContent).toContain('Connect a device to "phone"');
    const code = wrapper.findComponent(Qrcode);
    expect(code.props("value")).toBe(KEY);
    expect(code.props("margin")).toBeGreaterThanOrEqual(4);
    expect(dialog().textContent).toContain("A phone can't reach localhost.");
    expect(dialog().textContent).not.toContain(KEY);
    expect(dialog().textContent).toContain("Hidden key ending in 3f9a");

    findButton("Show API key", dialog()).click();
    await flushPromises();

    expect(dialog().textContent).toContain(KEY);
  });

  it("deletes the key after confirmation and reports it", async () => {
    apikeys.delete.mockResolvedValue(undefined);
    const { props } = await mountCard();

    await openMenu();
    menuItem("Delete key").click();
    await flushPromises();
    expect(dialog().textContent).toContain('Delete the key "phone"?');
    findButton("Delete key", dialog()).click();
    await flushPromises();

    expect(apikeys.delete).toHaveBeenCalledWith(KEY);
    expect(props.onDeleted).toHaveBeenCalled();
    await vi.waitFor(() => expect(bodyText()).toContain('API key "phone" deleted'));
  });

  it("keeps the dialog busy while the delete runs so it cannot be sent twice", async () => {
    let finish: () => void = () => {};
    apikeys.delete.mockReturnValue(
      new Promise<void>((resolve) => {
        finish = resolve;
      }),
    );
    await mountCard();
    await openMenu();
    menuItem("Delete key").click();
    await flushPromises();

    findButton("Delete key", dialog()).click();
    await flushPromises();
    const busy = findButton("Deleting…", dialog());
    expect(busy.getAttribute("aria-disabled")).toBe("true");
    busy.click();
    await flushPromises();
    expect(apikeys.delete).toHaveBeenCalledTimes(1);

    finish();
    await flushPromises();
    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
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
    const toggle = findButton("Show details for phone");
    const region = document.getElementById(toggle.getAttribute("aria-controls") ?? "");

    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(region?.hidden).toBe(true);
    expect(sync.devices).not.toHaveBeenCalled();
    expect(sync.history).not.toHaveBeenCalled();

    toggle.click();
    await flushPromises();

    expect(props["onUpdate:expanded"]).toHaveBeenCalledWith(true);
    expect(findButton("Hide details for phone").getAttribute("aria-expanded")).toBe("true");
    expect(region?.hidden).toBe(false);
    expect(region?.textContent).toContain("Devices");
    expect(sync.devices).toHaveBeenCalledWith(KEY);
  });
});
