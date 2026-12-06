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
  bytes: { received: 26 * MB, expected: 70 * MB },
  bytes_received: 40 * MB,
  uploaded_items: 1200,
  sent_items: 3,
  started_at: "2026-12-07T14:25:00Z",
  last_activity_at: "2026-12-07T14:25:12Z",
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

const panels = (): HTMLElement[] => [...document.querySelectorAll<HTMLElement>("section[data-sync-progress]")];

const panel = (): HTMLElement => {
  const [only, ...rest] = panels();
  if (!only || rest.length) throw new Error(`Expected one progress panel, found ${panels().length}`);
  return only;
};

const text = (element: Element | null | undefined): string =>
  (element?.textContent ?? "").replace(/\s+/g, " ").trim();

const paragraphs = (root: HTMLElement): string[] => [...root.querySelectorAll("p")].map(text);

const steps = (root: HTMLElement): string[] => [...root.querySelectorAll("ol > li")].map(text);

const announcement = (): string => text(document.querySelector("[data-sync-announcement]"));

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

      const heading = panel().querySelector("h3");
      expect(text(heading)).toBe("Galaxy Tab S9 is syncing");
      expect(panel().getAttribute("aria-labelledby")).toBe(heading?.id);
      expect(paragraphs(panel())).toEqual([
        "Started 12 seconds ago",
        "Receiving its library · part 3 of 8",
        "26 of 70 MB",
      ]);
    });

    it("shows a progress bar named Sync progress with the part as its value", async () => {
      await mountDetails();

      const bar = panel().querySelector("[role='progressbar']");
      expect(bar?.getAttribute("aria-label")).toBe("Sync progress");
      expect(bar?.getAttribute("aria-valuetext")).toBe("part 3 of 8");
      expect(bar?.getAttribute("aria-valuenow")).toBe("30");
    });

    it("gives the bar a percentage for a sync without parts", async () => {
      sync.progress.mockResolvedValue(listing(progress({ parts: null })));

      await mountDetails();

      const bar = panel().querySelector("[role='progressbar']");
      expect(bar?.getAttribute("aria-valuetext")).toBe("37%");
      expect(paragraphs(panel())).toEqual(["Started 12 seconds ago", "Receiving its library", "26 of 70 MB"]);
    });

    it("leaves out the megabytes and the bar when the upload has no known length", async () => {
      sync.progress.mockResolvedValue(listing(progress({ parts: null, bytes: { received: 5 * MB, expected: 0 } })));

      await mountDetails();

      expect(paragraphs(panel())).toEqual(["Started 12 seconds ago", "Receiving its library"]);
      expect(panel().querySelector("[role='progressbar']")).toBeNull();
    });

    it("says each step's state and marks the current one", async () => {
      sync.progress.mockResolvedValue(listing(progress({ stage: "merging" })));

      await mountDetails();

      expect(steps(panel())).toEqual([
        "Received from device, done",
        "Merging with the library, in progress",
        "Sending back what it lacks, not started",
      ]);
      const current = [...panel().querySelectorAll("ol > li")].filter((step) => step.hasAttribute("aria-current"));
      expect(current.map(text)).toEqual(["Merging with the library, in progress"]);
      expect(current[0]?.getAttribute("aria-current")).toBe("step");
    });

    it("spins only on the step in progress and stays still for reduced motion", async () => {
      await mountDetails();

      const spinners = [...panel().querySelectorAll("ol > li svg.animate-spin")];
      expect(spinners).toHaveLength(1);
      expect(spinners[0]?.closest("li")?.getAttribute("aria-current")).toBe("step");
      expect(spinners[0]?.classList.contains("motion-reduce:animate-none")).toBe(true);
      expect(spinners[0]?.getAttribute("aria-hidden")).toBe("true");
    });

    it("estimates the time left once it has watched the upload for three seconds", async () => {
      const received = [26, 30, 34, 38, 42].map((mb) => listing(progress({ parts: null, bytes: { received: mb * MB, expected: 70 * MB } })));
      received.forEach((list) => sync.progress.mockResolvedValueOnce(list));
      await mountDetails();

      await poll();
      await poll();
      expect(paragraphs(panel())).toContain("34 of 70 MB");

      await poll();
      expect(paragraphs(panel())).toContain("38 of 70 MB · about 8 seconds left");
    });

    it("shows one panel per device when two sync at once", async () => {
      sync.progress.mockResolvedValue(
        listing(progress(), progress({ device_id: "pixel", device_name: "Pixel", stage: "merging", parts: null })),
      );

      await mountDetails();

      expect(panels().map((section) => text(section.querySelector("h3")))).toEqual([
        "Galaxy Tab S9 is syncing",
        "Pixel is syncing",
      ]);
    });

    it("is absent while nothing syncs", async () => {
      sync.status.mockResolvedValue(IDLE);
      sync.progress.mockResolvedValue(listing());

      await mountDetails();

      expect(panels()).toEqual([]);
    });
  });

  describe("the announcement", () => {
    it("is one polite region that changes only when the stage does", async () => {
      sync.progress
        .mockResolvedValueOnce(listing(progress()))
        .mockResolvedValueOnce(listing(progress({ bytes: { received: 40 * MB, expected: 70 * MB } })))
        .mockResolvedValueOnce(listing(progress({ stage: "merging" })));
      await mountDetails();
      const region = document.querySelector("[data-sync-announcement]");
      const changes: string[] = [];
      new MutationObserver(() => changes.push(announcement())).observe(region as Node, {
        characterData: true,
        childList: true,
        subtree: true,
      });

      expect(document.querySelectorAll("[data-sync-announcement]")).toHaveLength(1);
      expect(region?.getAttribute("aria-live")).toBe("polite");
      expect(announcement()).toBe("Galaxy Tab S9: receiving its library");

      await poll();
      expect(changes).toEqual([]);

      await poll();
      expect(changes).toEqual(["Galaxy Tab S9: merging with the library"]);
    });

    it("is present and empty before any sync so a later change is announced", async () => {
      sync.status.mockResolvedValue(IDLE);
      sync.progress.mockResolvedValue(listing());

      await mountDetails();

      expect(document.querySelectorAll("[data-sync-announcement]")).toHaveLength(1);
      expect(announcement()).toBe("");
    });
  });

  describe("polling", () => {
    it("asks every second while the status says a sync is running", async () => {
      await mountDetails();
      expect(sync.progress).toHaveBeenCalledTimes(1);
      expect(sync.progress).toHaveBeenCalledWith("key1");

      await poll();
      await poll();

      expect(sync.progress).toHaveBeenCalledTimes(3);
    });

    it("does not ask at all while the key is idle", async () => {
      sync.status.mockResolvedValue(IDLE);

      await mountDetails();
      await poll(10_000);

      expect(sync.progress).not.toHaveBeenCalled();
    });

    it("keeps asking while a sync is listed even after the status stops saying so", async () => {
      sync.status.mockResolvedValue(IDLE);
      sync.progress.mockResolvedValue(listing(progress()));
      const { queryClient } = await mountDetails();
      queryClient.setQueryData(["syncProgress", "key1"], listing(progress()));
      await flushPromises();

      await poll();
      await poll();

      expect(sync.progress.mock.calls.length).toBeGreaterThanOrEqual(2);
    });

    it("stops while the tab is hidden and resumes when it shows again", async () => {
      await mountDetails();
      await poll();
      const before = sync.progress.mock.calls.length;

      focusManager.setFocused(false);
      await poll(5_000);
      expect(sync.progress).toHaveBeenCalledTimes(before);

      focusManager.setFocused(true);
      await poll();
      expect(sync.progress.mock.calls.length).toBeGreaterThan(before);
    });

    it("refetches the status, devices and history once when the sync ends, then goes quiet", async () => {
      sync.progress.mockResolvedValueOnce(listing(progress())).mockResolvedValue(listing());
      await mountDetails();
      sync.status.mockResolvedValue(IDLE);
      const before = {
        status: sync.status.mock.calls.length,
        devices: sync.devices.mock.calls.length,
        log: sync.log.mock.calls.length,
      };

      await poll();

      expect(panels()).toEqual([]);
      expect(sync.status.mock.calls.length - before.status).toBe(1);
      expect(sync.devices.mock.calls.length - before.devices).toBe(1);
      expect(sync.log.mock.calls.length - before.log).toBe(1);

      const asked = sync.progress.mock.calls.length;
      await poll(10_000);
      expect(sync.progress).toHaveBeenCalledTimes(asked);
      expect(sync.devices.mock.calls.length - before.devices).toBe(1);
    });

    it("stops asking when the details close", async () => {
      const { wrapper } = await mountDetails();
      await poll();
      const before = sync.progress.mock.calls.length;

      wrapper.unmount();
      await poll(5_000);

      expect(sync.progress).toHaveBeenCalledTimes(before);
    });

    it("shows no panel and backs off when progress cannot be loaded", async () => {
      sync.progress.mockRejectedValue(new Error("offline"));

      await mountDetails();
      await poll(4_000);

      expect(panels()).toEqual([]);
      expect(sync.progress.mock.calls.length).toBeLessThanOrEqual(2);
    });
  });

  describe("the device list", () => {
    it("badges the device that is syncing instead of how far behind it is", async () => {
      sync.devices.mockResolvedValue([
        device(),
        device({ id: 2, device_id: "pixel", device_name: "Pixel", last_status: "success", cursor: 12 }),
      ]);

      await mountDetails();

      const badges = (row: HTMLElement) => [...row.querySelectorAll("[data-slot='badge']")].map(text);
      expect(badges(deviceRow("Galaxy Tab S9"))).toEqual(["Syncing now"]);
      expect(badges(deviceRow("Pixel"))).toEqual(["Up to date"]);
    });

    it("goes back to the usual badge once the sync is over", async () => {
      sync.progress.mockResolvedValueOnce(listing(progress())).mockResolvedValue(listing());
      await mountDetails();
      sync.status.mockResolvedValue(IDLE);

      await poll();

      expect(text(deviceRow("Galaxy Tab S9").querySelector("[data-slot='badge']"))).toBe("Up to date");
    });
  });
});
