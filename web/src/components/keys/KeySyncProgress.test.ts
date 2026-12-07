import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient, focusManager } from "@tanstack/vue-query";
import { mountWithProviders } from "@/test/mountWithProviders";

const { sync } = vi.hoisted(() => ({
  sync: {
    status: vi.fn(),
    devices: vi.fn(),
    history: vi.fn(),
    log: vi.fn(),
    progress: vi.fn(),
    downloadHistoryUrl: vi.fn(() => "#"),
  },
}));

vi.mock("@/api/APIClient", () => ({ APIClient: { sync } }));

import KeyDetails from "./KeyDetails.vue";

const MB = 1024 * 1024;

const status = (extra: Partial<SyncStatus> = {}): SyncStatus => ({
  last_synced_at: "2026-12-07T14:00:00Z",
  last_event_at: "2026-12-07T14:25:00Z",
  last_event: "SYNC_STARTED",
  last_status: "running",
  last_device: "Galaxy Tab S9",
  last_message: "",
  last_protocol: "v2",
  data_size: 0,
  data_updated_at: null,
  seq: 12,
  syncing: 1,
  ...extra,
});

const IDLE = status({ last_status: "success", last_event: "SYNC_SUCCESS", syncing: 0 });

const device = (extra: Partial<SyncDevice> = {}): SyncDevice => ({
  id: 1,
  device_id: "tab-s9",
  device_name: "Galaxy Tab S9",
  display_name: "",
  app_name: "",
  app_version: "",
  last_seen: "2026-12-07T14:25:00Z",
  last_event: "SYNC_STARTED",
  last_status: "running",
  last_message: "",
  protocol: "v2",
  cursor: 12,
  created_at: "2026-12-01T09:00:00Z",
  ...extra,
});

const progress = (extra: Partial<SyncProgress> = {}): SyncProgress => ({
  device_id: "tab-s9",
  device_name: "Galaxy Tab S9",
  kind: "full",
  stage: "receiving",
  parts: { done: 2, total: 8 },
  upload: { received: 26 * MB, expected: 70 * MB },
  bytes_received: 40 * MB,
  uploaded_items: 1200,
  sent_items: 3,
  started_at: "2026-12-07T14:25:00Z",
  ...extra,
});

const listing = (...syncs: SyncProgress[]): SyncProgressList => ({ syncs });

const mountDetails = async () => {
  const mounted = mountWithProviders(KeyDetails, { keyValue: "key1" }, new QueryClient());
  await flushPromises();
  return mounted;
};

const poll = async (ms = 1_000) => {
  await vi.advanceTimersByTimeAsync(ms);
  await flushPromises();
};

const text = (element: Element | null | undefined): string =>
  (element?.textContent ?? "").replace(/\s+/g, " ").trim();

const accessibleName = (element: Element): string => {
  const labelledBy = element.getAttribute("aria-labelledby");
  return labelledBy ? text(document.getElementById(labelledBy)) : (element.getAttribute("aria-label") ?? "");
};

const regions = (): HTMLElement[] =>
  [...document.querySelectorAll<HTMLElement>("section")].filter((section) =>
    accessibleName(section).endsWith(" is syncing"),
  );

const region = (name: string): HTMLElement => {
  const found = regions().find((section) => accessibleName(section) === name);
  if (!found) throw new Error(`No region named ${name}`);
  return found;
};

const tabletPanel = (): HTMLElement => region("Galaxy Tab S9 is syncing");

const progressBar = (root: HTMLElement): Element | null =>
  [...root.querySelectorAll("[role='progressbar']")].find((bar) => accessibleName(bar) === "Sync progress") ?? null;

const stepItems = (root: HTMLElement): HTMLElement[] => {
  const list = [...root.querySelectorAll<HTMLElement>("ol, ul, [role='list']")].find(
    (candidate) => accessibleName(candidate) === "Sync steps",
  );
  if (!list) throw new Error("No list named Sync steps");
  return [...list.querySelectorAll<HTMLElement>(":scope > li")];
};

const paragraphs = (root: HTMLElement): string[] => [...root.querySelectorAll("p")].map(text);

const announcement = (): string => text([...document.querySelectorAll("[role='status']")].at(-1));

const deviceRow = (name: string): HTMLElement => {
  const row = [...document.querySelectorAll<HTMLElement>("[role='listitem']")].find((item) =>
    text(item).startsWith(name),
  );
  if (!row) throw new Error(`No device row for ${name}`);
  return row;
};

describe("live sync progress", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-12-07T14:25:12Z"));
    focusManager.setFocused(true);
    document.body.replaceChildren();
    Object.values(sync).forEach((mock) => mock.mockReset());
    sync.status.mockResolvedValue(status());
    sync.devices.mockResolvedValue([device()]);
    sync.history.mockResolvedValue([]);
    sync.log.mockResolvedValue({ entries: [], next_before: null });
    sync.progress.mockResolvedValue(listing(progress()));
  });

  afterEach(() => {
    focusManager.setFocused(undefined);
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  describe("the panel", () => {
    it("names the device, when it started, the stage and how far along it is", async () => {
      await mountDetails();

      expect(regions().map(accessibleName)).toEqual(["Galaxy Tab S9 is syncing"]);
      expect(paragraphs(tabletPanel())).toEqual([
        "Started 12 seconds ago",
        "Receiving its library · part 3 of 8",
        "26 of 70 MB",
      ]);
    });

    it("shows a progress bar named Sync progress with the part as its value", async () => {
      await mountDetails();

      const bar = progressBar(tabletPanel());
      expect(bar?.getAttribute("aria-valuetext")).toBe("part 3 of 8");
      expect(bar?.getAttribute("aria-valuenow")).toBe("30");
    });

    it("gives the bar a percentage for a sync without parts", async () => {
      sync.progress.mockResolvedValue(listing(progress({ parts: null })));

      await mountDetails();

      expect(progressBar(tabletPanel())?.getAttribute("aria-valuetext")).toBe("37%");
      expect(paragraphs(tabletPanel())).toEqual(["Started 12 seconds ago", "Receiving its library", "26 of 70 MB"]);
    });

    it("leaves the part out for a sync sent in one part", async () => {
      sync.progress.mockResolvedValue(listing(progress({ parts: { done: 0, total: 1 } })));

      await mountDetails();

      expect(paragraphs(tabletPanel())).toContain("Receiving its library");
      expect(progressBar(tabletPanel())?.getAttribute("aria-valuetext")).toBe("37%");
    });

    it("leaves out the megabytes and the bar when the upload has no known length", async () => {
      sync.progress.mockResolvedValue(listing(progress({ parts: null, upload: { received: 5 * MB, expected: 0 } })));

      await mountDetails();

      expect(paragraphs(tabletPanel())).toEqual(["Started 12 seconds ago", "Receiving its library"]);
      expect(progressBar(tabletPanel())).toBeNull();
    });

    it("lists the sync steps with each one's state and marks the current one", async () => {
      sync.progress.mockResolvedValue(listing(progress({ stage: "merging" })));

      await mountDetails();

      const items = stepItems(tabletPanel());
      expect(items.map(text)).toEqual([
        "Received from device, done",
        "Merging with the library, in progress",
        "Sending back what it lacks, not started",
      ]);
      expect(items.map((item) => item.getAttribute("aria-current"))).toEqual([null, "step", null]);
    });

    it("says the device is still being received from while the upload runs", async () => {
      await mountDetails();

      expect(stepItems(tabletPanel()).map(text)).toEqual([
        "Receiving from device, in progress",
        "Merging with the library, not started",
        "Sending back what it lacks, not started",
      ]);
    });

    it("hides the step icons from assistive technology", async () => {
      await mountDetails();

      const icons = stepItems(tabletPanel()).flatMap((item) => [...item.querySelectorAll("svg")]);
      expect(icons).toHaveLength(3);
      expect(icons.every((icon) => icon.getAttribute("aria-hidden") === "true")).toBe(true);
    });

    it("estimates the time left once it has watched the upload for three seconds", async () => {
      const received = [26, 30, 34, 38, 42].map((mb) =>
        listing(progress({ parts: null, upload: { received: mb * MB, expected: 70 * MB } })),
      );
      received.forEach((list) => sync.progress.mockResolvedValueOnce(list));
      await mountDetails();

      await poll();
      await poll();
      expect(paragraphs(tabletPanel())).toContain("34 of 70 MB");

      await poll();
      expect(paragraphs(tabletPanel())).toContain("38 of 70 MB · about 8 seconds left");
    });

    it("shows one panel per device when two sync at once", async () => {
      sync.progress.mockResolvedValue(
        listing(progress(), progress({ device_id: "pixel", device_name: "Pixel", stage: "merging", parts: null })),
      );

      await mountDetails();

      expect(regions().map(accessibleName)).toEqual(["Galaxy Tab S9 is syncing", "Pixel is syncing"]);
    });

    it("is absent while nothing syncs", async () => {
      sync.status.mockResolvedValue(IDLE);
      sync.progress.mockResolvedValue(listing());

      await mountDetails();

      expect(regions()).toEqual([]);
    });
  });

  describe("the announcement", () => {
    it("says when a device starts and when it finishes, and nothing for a stage change", async () => {
      sync.status.mockResolvedValue(IDLE);
      sync.progress
        .mockResolvedValueOnce(listing())
        .mockResolvedValueOnce(listing(progress()))
        .mockResolvedValueOnce(listing(progress({ stage: "merging" })))
        .mockResolvedValue(listing());
      await mountDetails();
      expect(announcement()).toBe("");

      await poll(5_000);
      expect(announcement()).toBe("Galaxy Tab S9 started syncing");

      await poll();
      expect(announcement()).toBe("Galaxy Tab S9 started syncing");

      await poll();
      expect(announcement()).toBe("Galaxy Tab S9 finished syncing");
    });

    it("keeps the sync through a failed poll, without an announcement or a refetch", async () => {
      sync.status.mockResolvedValue(IDLE);
      sync.progress
        .mockResolvedValueOnce(listing())
        .mockResolvedValueOnce(listing(progress()))
        .mockRejectedValueOnce(new Error("offline"))
        .mockResolvedValue(listing(progress({ stage: "merging" })));
      await mountDetails();
      await poll(5_000);
      expect(announcement()).toBe("Galaxy Tab S9 started syncing");
      const before = {
        status: sync.status.mock.calls.length,
        devices: sync.devices.mock.calls.length,
        log: sync.log.mock.calls.length,
      };

      await poll();

      expect(regions()).toHaveLength(1);
      expect(announcement()).toBe("Galaxy Tab S9 started syncing");

      await poll(5_000);

      expect(regions()).toHaveLength(1);
      expect(announcement()).toBe("Galaxy Tab S9 started syncing");
      expect(sync.status.mock.calls.length - before.status).toBe(0);
      expect(sync.devices.mock.calls.length - before.devices).toBe(0);
      expect(sync.log.mock.calls.length - before.log).toBe(0);
    });

    it("stops showing a sync after three failed polls in a row", async () => {
      sync.status.mockResolvedValue(IDLE);
      sync.progress
        .mockResolvedValueOnce(listing())
        .mockResolvedValueOnce(listing(progress()))
        .mockRejectedValue(new Error("offline"));
      await mountDetails();
      await poll(5_000);
      expect(regions()).toHaveLength(1);

      await poll();
      await poll(5_000);
      expect(regions()).toHaveLength(1);

      await poll(5_000);

      expect(regions()).toHaveLength(0);
      expect(announcement()).toBe("Galaxy Tab S9 started syncing");
    });

    it("announces a second device on its own", async () => {
      const pixel = progress({ device_id: "pixel", device_name: "Pixel" });
      sync.progress.mockResolvedValueOnce(listing(progress())).mockResolvedValue(listing(progress(), pixel));
      await mountDetails();
      expect(announcement()).toBe("Galaxy Tab S9 started syncing");

      await poll();

      expect(announcement()).toBe("Pixel started syncing");
    });

    it("keeps the backup status region first, so both are announced apart", async () => {
      await mountDetails();

      expect(document.querySelectorAll("[role='status']").length).toBeGreaterThanOrEqual(2);
    });
  });

  describe("polling", () => {
    it("asks every five seconds while the key is idle", async () => {
      sync.status.mockResolvedValue(IDLE);
      sync.progress.mockResolvedValue(listing());
      await mountDetails();
      expect(sync.progress).toHaveBeenCalledTimes(1);
      expect(sync.progress).toHaveBeenCalledWith("key1");

      await poll(4_000);
      expect(sync.progress).toHaveBeenCalledTimes(1);

      await poll(1_000);
      expect(sync.progress).toHaveBeenCalledTimes(2);
    });

    it("speeds up to every second once a sync is listed and slows down again when it ends", async () => {
      sync.status.mockResolvedValue(IDLE);
      sync.progress
        .mockResolvedValueOnce(listing())
        .mockResolvedValueOnce(listing(progress()))
        .mockResolvedValueOnce(listing(progress()))
        .mockResolvedValue(listing());
      await mountDetails();

      await poll(5_000);
      expect(sync.progress).toHaveBeenCalledTimes(2);
      await poll();
      expect(sync.progress).toHaveBeenCalledTimes(3);
      await poll();
      expect(sync.progress).toHaveBeenCalledTimes(4);

      await poll(4_000);
      expect(sync.progress).toHaveBeenCalledTimes(4);
      await poll(1_000);
      expect(sync.progress).toHaveBeenCalledTimes(5);
    });

    it("stops while the tab is hidden and resumes when it shows again", async () => {
      await mountDetails();
      await poll();
      const before = sync.progress.mock.calls.length;

      focusManager.setFocused(false);
      await poll(20_000);
      expect(sync.progress).toHaveBeenCalledTimes(before);

      focusManager.setFocused(true);
      await poll();
      expect(sync.progress.mock.calls.length).toBeGreaterThan(before);
    });

    it("refetches the status once when it notices a sync starting", async () => {
      sync.status.mockResolvedValue(IDLE);
      sync.progress.mockResolvedValueOnce(listing()).mockResolvedValue(listing(progress()));
      await mountDetails();
      const before = sync.status.mock.calls.length;

      await poll(5_000);
      expect(sync.status.mock.calls.length - before).toBe(1);

      await poll();
      await poll();
      expect(sync.status.mock.calls.length - before).toBe(1);
    });

    it("refetches the status, devices and history once when the sync ends", async () => {
      sync.progress.mockResolvedValueOnce(listing(progress())).mockResolvedValue(listing());
      await mountDetails();
      sync.status.mockResolvedValue(IDLE);
      const before = {
        status: sync.status.mock.calls.length,
        devices: sync.devices.mock.calls.length,
        log: sync.log.mock.calls.length,
      };

      await poll();

      expect(regions()).toEqual([]);
      expect(sync.status.mock.calls.length - before.status).toBe(1);
      expect(sync.devices.mock.calls.length - before.devices).toBe(1);
      expect(sync.log.mock.calls.length - before.log).toBe(1);

      await poll(10_000);
      expect(sync.devices.mock.calls.length - before.devices).toBe(1);
    });

    it("stops asking when the details close", async () => {
      const { wrapper } = await mountDetails();
      await poll();
      const before = sync.progress.mock.calls.length;

      wrapper.unmount();
      await poll(20_000);

      expect(sync.progress).toHaveBeenCalledTimes(before);
    });

    it("shows no panel and asks only every five seconds when progress cannot be loaded", async () => {
      sync.progress.mockRejectedValue(new Error("offline"));

      await mountDetails();
      await poll(4_000);

      expect(regions()).toEqual([]);
      expect(sync.progress).toHaveBeenCalledTimes(1);
    });
  });

  describe("the device list", () => {
    it("badges the device that is syncing instead of how far behind it is", async () => {
      sync.devices.mockResolvedValue([
        device(),
        device({ id: 2, device_id: "pixel", device_name: "Pixel", last_status: "success", cursor: 12 }),
      ]);

      await mountDetails();

      expect(text(deviceRow("Galaxy Tab S9"))).toContain("Syncing now");
      expect(text(deviceRow("Galaxy Tab S9"))).not.toContain("Up to date");
      expect(text(deviceRow("Pixel"))).toContain("Up to date");
      expect(text(deviceRow("Pixel"))).not.toContain("Syncing now");
    });

    it("goes back to the usual badge once the sync is over", async () => {
      sync.progress.mockResolvedValueOnce(listing(progress())).mockResolvedValue(listing());
      await mountDetails();
      sync.status.mockResolvedValue(IDLE);

      await poll();

      expect(deviceRow("Galaxy Tab S9").textContent).toContain("Up to date");
    });
  });
});
