import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia } from "pinia";
import { createTestRouter } from "@/test/testRouter";
import { ApiError } from "@/api/ApiError";
import { bodyText, dialog, findButton, isDialogOpen, mountWithProviders } from "@/test/mountWithProviders";

const { sync } = vi.hoisted(() => ({
  sync: {
    status: vi.fn(),
    devices: vi.fn(),
    history: vi.fn(),
    log: vi.fn(() => Promise.resolve({ entries: [], next_before: null })),
    restore: vi.fn(),
    deleteDevice: vi.fn(),
    downloadHistoryUrl: vi.fn(
      (key: string, id: number) => `/api/sync/admin/${key}/history/${id}/download`,
    ),
  },
}));

vi.mock("@/api/APIClient", () => ({ APIClient: { sync } }));

import KeyDetails from "./KeyDetails.vue";

const mountDetails = async (queryClient = new QueryClient()) => {
  const mounted = mountWithProviders(KeyDetails, { keyValue: "key1" }, queryClient);
  await flushPromises();
  return mounted;
};

const mountRoutedDetails = async () => {
  const router = await createTestRouter("/keys");
  const mounted = mountWithProviders(KeyDetails, { keyValue: "key1" }, new QueryClient(), createPinia(), [router]);
  await flushPromises();
  return mounted;
};

const failurePanel = (): HTMLElement | null => document.querySelector<HTMLElement>("[data-failure-panel]");

const section = (heading: string): HTMLElement => {
  const title = [...document.querySelectorAll("h3")].find((h) => h.textContent?.trim() === heading);
  const container = title?.parentElement;
  if (!container) throw new Error(`No section titled ${heading}`);
  return container;
};

const rows = (heading: string): HTMLElement[] => [
  ...section(heading).querySelectorAll<HTMLElement>("li, [role='listitem']"),
];

const tile = (label: string): string => {
  const term = [...document.querySelectorAll("dt")].find((dt) => dt.textContent?.trim() === label);
  return term?.parentElement?.textContent ?? "";
};

const device = (overrides: Partial<SyncDevice>): SyncDevice => ({
  id: 1,
  device_id: "dev-a",
  device_name: "",
  display_name: "",
  app_name: "",
  app_version: "",
  last_seen: "2026-08-30T15:04:27Z",
  last_event: "",
  last_status: "",
  last_message: "",
  protocol: "v2",
  cursor: 0,
  created_at: "2026-08-30T15:00:00Z",
  ...overrides,
});

const statusWithPayload = (extra: Partial<SyncStatus>): SyncStatus => ({
  last_synced_at: "2026-12-05T13:25:19Z",
  last_event_at: "2026-12-05T13:25:19Z",
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_device: "Phone",
  last_message: "",
  last_protocol: "v2",
  data_size: 5033164,
  data_updated_at: "2026-12-05T13:10:00Z",
  seq: 58,
  history_limit: 10,
  payload_interval_seconds: 900,
  ...extra,
});

describe("KeyDetails", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(sync).forEach((mock) => mock.mockClear());
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("lists devices and backups from a server that predates protocol, seq and counts", async () => {
    sync.status.mockResolvedValue({
      last_synced_at: "2026-08-30T15:04:27Z",
      last_event_at: "2026-08-30T15:04:27Z",
      last_event: "SYNC_SUCCESS",
      last_status: "success",
      last_device: "Phone",
      last_message: "",
      data_size: 5033164,
      data_updated_at: "2026-08-30T15:04:27Z",
    });
    sync.devices.mockResolvedValue([
      device({ id: 1, device_id: "dev-a", device_name: "Phone", protocol: "v2", cursor: 12 }),
      device({ id: 2, device_id: "dev-b", protocol: "v1" }),
    ]);
    sync.history.mockResolvedValue([
      { id: 10, etag: "seq=12", size: 5033164, created_at: "2026-08-30T15:04:27Z" },
      { id: 9, etag: "seq=11", size: 5033000, created_at: "2026-08-30T15:00:00Z" },
    ]);

    await mountDetails();

    expect(bodyText()).toContain("uses the older sync method");
    expect(tile("Library")).not.toContain("manga");

    const deviceRows = rows("Devices");
    expect(deviceRows).toHaveLength(2);
    expect(deviceRows[0]?.textContent).toContain("Phone");
    expect(deviceRows[0]?.textContent).not.toContain("Up to date");
    expect(deviceRows[1]?.textContent).toContain("dev-b");
    expect(deviceRows[1]?.textContent).toContain("Update the app");

    const backupRows = rows("Backups");
    expect(backupRows).toHaveLength(2);
    expect(backupRows[0]?.textContent).toContain("Current");
    expect(backupRows[0]?.textContent).toContain("from the server");
    expect(backupRows[0]?.textContent).not.toContain("Restore");
    expect(backupRows[1]?.textContent).toContain("4.8 MB");
    expect(backupRows[1]?.textContent).toContain("Restore");
  });

  it("flags an older-method key and shows lag and library counts", async () => {
    sync.status.mockResolvedValue({
      ...statusWithPayload({}),
      last_event_at: null,
      last_event: "",
      last_status: "",
      last_device: "",
      last_protocol: "v1",
      data_size: 1024,
      seq: 12,
      manga_count: 42,
      chapter_count: 800,
      category_count: 3,
      history_limit: 10,
      payload_interval_seconds: undefined,
    });
    sync.devices.mockResolvedValue([
      device({ id: 3, device_id: "legacy", protocol: "v1", cursor: 12 }),
      device({ id: 4, device_id: "dev-c", device_name: "Tablet", protocol: "v2", cursor: 9 }),
    ]);
    sync.history.mockResolvedValue([
      { id: 11, etag: "uuid=abc", size: 1024, created_at: "2026-08-30T15:04:27Z" },
    ]);

    await mountDetails();

    expect(bodyText()).toContain("uses the older sync method");
    expect(tile("Library")).toContain("42 manga");
    expect(tile("Library")).toContain("800 chapters");
    expect(tile("Library")).toContain("3 categories");
    expect(tile("Devices")).toContain("2 devices");
    expect(tile("Devices")).toContain("1 up to date");
    expect(tile("Devices")).toContain("1 behind");
    expect(section("Backups").textContent).toContain("keeping the last 10.");

    const deviceRows = rows("Devices");
    expect(deviceRows[0]?.textContent).toContain("Legacy device");
    expect(deviceRows[0]?.textContent).toContain("Up to date");
    expect(deviceRows[1]?.textContent).toContain("3 changes behind");

    const backupRows = rows("Backups");
    expect(backupRows[0]?.textContent).toContain("from a device");
    expect(backupRows[0]?.querySelector("a[href]")?.getAttribute("href")).toContain(
      "/history/11/download",
    );
  });

  it("collapses the legacy aggregate into a tagged device", async () => {
    sync.status.mockResolvedValue(
      statusWithPayload({ last_protocol: "v1", seq: 4, payload_due_at: null }),
    );
    sync.devices.mockResolvedValue([
      device({ id: 1, device_id: "My Phone", device_name: "My Phone", protocol: "v1", cursor: 0 }),
      device({ id: 2, device_id: "legacy", protocol: "v1", cursor: 4 }),
    ]);
    sync.history.mockResolvedValue([]);

    await mountDetails();

    const deviceRows = rows("Devices");
    expect(deviceRows).toHaveLength(1);
    expect(deviceRows[0]?.textContent).toContain("My Phone");
    expect(deviceRows[0]?.textContent).not.toContain("Legacy device");
    expect(deviceRows[0]?.textContent).not.toContain("Up to date");
    expect(deviceRows[0]?.textContent).not.toContain("behind");
    expect(bodyText()).toContain("My Phone uses the older sync method");
  });

  it("shows empty states", async () => {
    sync.status.mockRejectedValue(new ApiError("", 404));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([]);

    await mountDetails();

    expect(tile("Server backup")).toContain("Not saved yet");
    expect(section("Devices").textContent).toContain("Devices appear here after their first sync.");
    expect(section("Backups").textContent).toContain("No backups yet.");
    expect(bodyText()).not.toContain("older sync method");
  });

  it("says when the next backup is saved", async () => {
    const due = new Date(Date.now() + 12.5 * 60_000).toISOString();
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: due }));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([]);

    const { wrapper } = await mountDetails();

    expect(section("Backups").textContent).toContain("Next backup in 13 minutes");
    expect(section("Backups").textContent).toContain(
      "Saved at most every 15 minutes after a change, keeping the last 10.",
    );
    expect(section("Backups").textContent).toContain(
      "Your recent syncs are already saved and on your devices.",
    );
    expect(section("Backups").textContent).toContain("No backups yet.");
    expect(section("Backups").textContent).not.toContain("First backup in 13 minutes.");
    expect(tile("Server backup")).toContain("next in 13 minutes");
    expect(document.querySelector("[role='status']")?.textContent).toBe(
      "Backup pending",
    );
    wrapper.unmount();
  });

  it("says when the first backup is saved", async () => {
    const due = new Date(Date.now() + 8.5 * 60_000).toISOString();
    sync.status.mockResolvedValue(
      statusWithPayload({ payload_due_at: due, data_size: 0, data_updated_at: null }),
    );
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([]);

    const { wrapper } = await mountDetails();

    expect(tile("Server backup")).toContain("Not saved yet");
    expect(section("Backups").textContent).toContain("First backup in 9 minutes");
    wrapper.unmount();
  });

  it("says the backup is being updated once it is due", async () => {
    const due = new Date(Date.now() - 5_000).toISOString();
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: due }));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([]);

    const { wrapper } = await mountDetails();

    expect(section("Backups").textContent).toContain("Saving a backup…");
    expect(document.querySelector("[role='status']")?.textContent).toBe("Saving a backup");
    wrapper.unmount();
  });

  it("shows no pending note when the backup is current", async () => {
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([]);

    await mountDetails();

    expect(section("Backups").textContent).not.toContain("Next backup");
    expect(section("Backups").textContent).toContain("No backups yet.");
    expect(document.querySelector("[role='status']")?.textContent).toBe("");
  });

  it("reloads backups when one pending backup is replaced by the next", async () => {
    const firstDue = new Date(Date.now() - 5_000).toISOString();
    const nextDue = new Date(Date.now() + 14 * 60_000).toISOString();
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: firstDue }));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([]);
    const queryClient = new QueryClient();

    const { wrapper } = await mountDetails(queryClient);
    expect(sync.history).toHaveBeenCalledTimes(1);

    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: nextDue }));
    await queryClient.refetchQueries({ queryKey: ["syncStatus", "key1"] });
    await flushPromises();

    expect(sync.history).toHaveBeenCalledTimes(2);
    wrapper.unmount();
  });

  it("restores an earlier backup after confirmation", async () => {
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([
      { id: 10, etag: "seq=12", size: 5033164, created_at: "2026-08-30T15:04:27Z" },
      { id: 9, etag: "seq=11", size: 5033000, created_at: "2026-08-30T15:00:00Z" },
    ]);
    sync.restore.mockResolvedValue({ etag: "seq=13" });
    await mountDetails();
    const trigger = findButton(/^Restore/, rows("Backups")[1]);

    trigger.click();
    await flushPromises();
    expect(dialog().textContent).toContain("Restore the backup from");
    findButton("Restore backup", dialog()).click();
    await flushPromises();

    expect(sync.restore).toHaveBeenCalledWith("key1", 9);
    await vi.waitFor(() => expect(bodyText()).toContain("Backup restored"));
    await vi.waitFor(() => expect(document.activeElement).toBe(trigger));
  });

  it("keeps the backup when restore is cancelled", async () => {
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([
      { id: 10, etag: "seq=12", size: 5033164, created_at: "2026-08-30T15:04:27Z" },
      { id: 9, etag: "seq=11", size: 5033000, created_at: "2026-08-30T15:00:00Z" },
    ]);
    await mountDetails();

    findButton(/^Restore/, rows("Backups")[1]).click();
    await flushPromises();
    findButton("Cancel", dialog()).click();
    await flushPromises();

    expect(sync.restore).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
  });

  it("says so when a restore fails", async () => {
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([
      { id: 10, etag: "seq=12", size: 5033164, created_at: "2026-08-30T15:04:27Z" },
      { id: 9, etag: "seq=11", size: 5033000, created_at: "2026-08-30T15:00:00Z" },
    ]);
    sync.restore.mockRejectedValue(new Error("boom"));
    await mountDetails();

    findButton(/^Restore/, rows("Backups")[1]).click();
    await flushPromises();
    findButton("Restore backup", dialog()).click();
    await flushPromises();

    await vi.waitFor(() =>
      expect(bodyText()).toContain("Could not restore the backup. Try again."),
    );
  });

  it("forgets a device after confirmation", async () => {
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([
      device({ id: 7, device_id: "dev-a", device_name: "Pixel 9", cursor: 58 }),
    ]);
    sync.history.mockResolvedValue([]);
    sync.deleteDevice.mockResolvedValue(undefined);
    await mountDetails();

    findButton("Forget Pixel 9").click();
    await flushPromises();
    expect(dialog().textContent).toContain("Forget Pixel 9?");
    findButton("Forget device", dialog()).click();
    await flushPromises();

    expect(sync.deleteDevice).toHaveBeenCalledWith("key1", 7);
    await vi.waitFor(() => expect(bodyText()).toContain("Pixel 9 forgotten"));
  });

  it("shows the three newest backups and reveals the older ones on request", async () => {
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue(
      [14, 13, 12, 11, 10].map((id) => ({
        id,
        etag: `seq=${id}`,
        size: 1024,
        created_at: `2026-08-30T15:${id}:00Z`,
      })),
    );
    await mountDetails();
    const more = findButton("Show 2 older backups");
    expect(rows("Backups")).toHaveLength(3);
    expect(more.getAttribute("aria-expanded")).toBe("false");

    more.click();
    await flushPromises();

    expect(rows("Backups")).toHaveLength(5);
    expect(findButton("Hide older backups").getAttribute("aria-expanded")).toBe("true");
  });

  it("shows each device's ID and what the legacy row stands for", async () => {
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([
      device({ id: 1, device_id: "pixel-9-id", device_name: "Pixel 9", cursor: 58 }),
      device({ id: 2, device_id: "legacy", protocol: "v1", cursor: 58 }),
    ]);
    sync.history.mockResolvedValue([]);

    await mountDetails();

    const deviceRows = rows("Devices");
    expect(deviceRows[0]?.querySelector("code")?.textContent).toBe("pixel-9-id");
    expect(deviceRows[1]?.textContent).toContain(
      "Older apps without a device name share this row.",
    );
  });

  it("names each backup by the day and time it was saved", async () => {
    const today = new Date(Date.now() - 60_000).toISOString();
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([
      { id: 11, etag: "seq=13", size: 1024, created_at: today },
      { id: 10, etag: "uuid=abc", size: 1024, created_at: "2026-08-30T15:04:27Z" },
    ]);

    await mountDetails();

    const [newest, older] = rows("Backups");
    expect(newest?.querySelector("time")?.textContent).toMatch(/^(Today|Yesterday) at \d{2}:\d{2}$/);
    expect(newest?.querySelector("time")?.getAttribute("datetime")).toBe(today);
    expect(newest?.textContent).toContain("1.0 KB · from the server");
    expect(older?.querySelector("time")?.textContent).toMatch(/^\d{1,2} August 2026 at \d{2}:\d{2}$/);
    expect(older?.textContent).toContain("1.0 KB · from a device");
  });

  it("lists backups underneath the devices", async () => {
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([device({ id: 7, device_id: "a", device_name: "Pixel 9", cursor: 58 })]);
    sync.history.mockResolvedValue([]);

    await mountDetails();

    const devices = section("Devices");
    const backups = section("Backups");
    expect(devices.compareDocumentPosition(backups) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(devices.contains(backups)).toBe(false);
  });

  it("shows how close the next backup is while one is scheduled", async () => {
    const due = new Date(Date.now() + 7.5 * 60_000).toISOString();
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: due }));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([]);

    const { wrapper } = await mountDetails();

    const bar = document.querySelector("[role='progressbar']");
    expect(bar?.getAttribute("aria-label")).toBe("Time until the next backup");
    expect(Number(bar?.getAttribute("aria-valuenow"))).toBeCloseTo(50, 0);
    expect(tile("Server backup")).toContain("next in 8 minutes");
    wrapper.unmount();
  });

  it("shows no progress when no backup is scheduled or the interval is unknown", async () => {
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([]);
    const idle = await mountDetails();
    expect(document.querySelector("[role='progressbar']")).toBeNull();
    idle.wrapper.unmount();

    document.body.replaceChildren();
    const due = new Date(Date.now() + 5 * 60_000).toISOString();
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: due, payload_interval_seconds: undefined }));
    const unknown = await mountDetails();
    expect(tile("Server backup")).toContain("next in 5 minutes");
    expect(document.querySelector("[role='progressbar']")).toBeNull();
    unknown.wrapper.unmount();
  });

  it("shows placeholders in the summary until the status has loaded", async () => {
    sync.status.mockReturnValue(new Promise(() => {}));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([]);

    await mountDetails();

    expect(tile("Library")).not.toContain("Not counted yet");
    expect(tile("Server backup")).not.toContain("Not saved yet");
    expect(document.querySelectorAll("dl [data-slot='skeleton']").length).toBeGreaterThanOrEqual(2);
  });

  it("keeps the restore busy while it runs so it cannot be sent twice", async () => {
    let finish: (value: { etag: string }) => void = () => {};
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([
      { id: 10, etag: "seq=12", size: 5033164, created_at: "2026-08-30T15:04:27Z" },
      { id: 9, etag: "seq=11", size: 5033000, created_at: "2026-08-30T15:00:00Z" },
    ]);
    sync.restore.mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    await mountDetails();

    findButton(/^Restore/, rows("Backups")[1]).click();
    await flushPromises();
    findButton("Restore backup", dialog()).click();
    await flushPromises();
    const busy = findButton("Restoring…", dialog());
    expect(busy.getAttribute("aria-disabled")).toBe("true");
    busy.click();
    await flushPromises();
    expect(sync.restore).toHaveBeenCalledTimes(1);

    finish({ etag: "seq=13" });
    await flushPromises();
    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
  });

  it("moves focus to the next device after one is forgotten", async () => {
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([
      device({ id: 7, device_id: "a", device_name: "Pixel 9", cursor: 58 }),
      device({ id: 8, device_id: "b", device_name: "Tablet", cursor: 58 }),
    ]);
    sync.history.mockResolvedValue([]);
    sync.deleteDevice.mockResolvedValue(undefined);
    await mountDetails();

    sync.devices.mockResolvedValue([device({ id: 8, device_id: "b", device_name: "Tablet", cursor: 58 })]);
    findButton("Forget Pixel 9").click();
    await flushPromises();
    findButton("Forget device", dialog()).click();
    await flushPromises();

    await vi.waitFor(() => expect(document.activeElement).toBe(findButton("Forget Tablet")));
  });

  it("moves focus to the devices heading after the last device is forgotten", async () => {
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([device({ id: 7, device_id: "a", device_name: "Pixel 9", cursor: 58 })]);
    sync.history.mockResolvedValue([]);
    sync.deleteDevice.mockResolvedValue(undefined);
    await mountDetails();

    sync.devices.mockResolvedValue([]);
    findButton("Forget Pixel 9").click();
    await flushPromises();
    findButton("Forget device", dialog()).click();
    await flushPromises();

    await vi.waitFor(() => expect(document.activeElement?.textContent?.trim()).toBe("Devices"));
  });

  it("fetches devices and backups for its key only", async () => {
    sync.status.mockResolvedValue(statusWithPayload({ payload_due_at: null }));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([]);

    await mountDetails();

    expect(sync.devices).toHaveBeenCalledWith("key1");
    expect(sync.history).toHaveBeenCalledWith("key1");
  });

  describe("a failed sync", () => {
    beforeEach(() => {
      sync.devices.mockResolvedValue([]);
      sync.history.mockResolvedValue([]);
    });

    it("explains an upload over the size limit with the setting to raise and says nothing was lost", async () => {
      sync.status.mockResolvedValue(
        statusWithPayload({
          last_status: "error",
          last_event: "SYNC_ERROR",
          last_device: "Kindle",
          last_message: "The upload is larger than the server's limit. Raise syncMaxBodySizeMB on the server.",
        }),
      );

      await mountRoutedDetails();

      const panel = failurePanel();
      expect(panel?.querySelector("h3")?.textContent?.trim()).toBe("Kindle's library is over the upload size limit");
      expect(panel?.querySelector("code")?.textContent).toBe("syncMaxBodySizeMB");
      expect(findButton(/^Copy\ssetting name/, panel ?? document.body)).toBeTruthy();
      expect(panel?.textContent).toContain("Behind a reverse proxy?");
      expect(panel?.textContent).toContain("Nothing was lost.");
      expect(panel?.textContent).not.toContain("unchanged");
      const logs = [...(panel?.querySelectorAll("a") ?? [])].find((a) => a.textContent?.trim() === "View logs");
      expect(logs?.getAttribute("href")).toBe("/logs");
      expect(document.querySelector("[role='alert']")).toBeNull();
    });

    it("makes no promise for a gateway error and keeps the proxy's page out of the text", async () => {
      sync.status.mockResolvedValue(
        statusWithPayload({
          last_status: "error",
          last_device: "Kindle",
          last_message: "Failed to sync: 502 <html><head><title>502 Bad Gateway</title></head></html>",
        }),
      );

      await mountRoutedDetails();

      const panel = failurePanel();
      expect(panel?.querySelector("h3")?.textContent?.trim()).toBe("The reverse proxy could not reach SyncYomi");
      expect(panel?.textContent).not.toContain("<");
      expect(panel?.textContent).not.toContain("Nothing was lost");
    });

    it("shows a message it does not recognise as the app sent it, without a fix or a promise", async () => {
      sync.status.mockResolvedValue(
        statusWithPayload({ last_status: "error", last_device: "Kindle", last_message: "Could not reach the host" }),
      );

      await mountRoutedDetails();

      const panel = failurePanel();
      expect(panel?.textContent).toContain("Kindle's last sync failed");
      expect(panel?.textContent).toContain("The app reported: Could not reach the host");
      expect(panel?.textContent).not.toContain("How to fix it");
      expect(panel?.textContent).not.toContain("Nothing was lost");
    });

    it("shows no explanation while the key is in sync", async () => {
      sync.status.mockResolvedValue(statusWithPayload({}));

      await mountRoutedDetails();

      expect(failurePanel()).toBeNull();
    });
  });
});
