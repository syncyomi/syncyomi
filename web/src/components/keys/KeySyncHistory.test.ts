import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { reactive } from "vue";
import { ApiError } from "@/api/ApiError";
import { findButton, mountWithProviders } from "@/test/mountWithProviders";

const { sync } = vi.hoisted(() => ({ sync: { log: vi.fn() } }));

vi.mock("@/api/APIClient", () => ({ APIClient: { sync } }));

import KeySyncHistory from "./KeySyncHistory.vue";

const NOW = new Date(2026, 11, 7, 15, 0).getTime();

const NO_CHANGES: SyncChanges = {
  manga_added: 0,
  manga_changed: 0,
  manga_removed: 0,
  chapters_added: 0,
  chapters_changed: 0,
  chapters_removed: 0,
  chapters_read: 0,
  categories_added: 0,
  categories_changed: 0,
  categories_removed: 0,
  categories_renamed: 0,
  history_changed: 0,
  other_changed: 0,
};

const entry = (id: number, overrides: Partial<SyncLogEntry> = {}, changes: Partial<SyncChanges> = {}): SyncLogEntry => ({
  id,
  device_id: "dev-a",
  device_name: "Pixel",
  protocol: "v2",
  kind: "delta",
  status: "success",
  message: "",
  started_at: new Date(2026, 11, 7, 14, 25).toISOString(),
  finished_at: new Date(2026, 11, 7, 14, 25).toISOString(),
  duration_ms: 8,
  uploaded_items: 0,
  sent_items: 0,
  bytes_received: 0,
  ...overrides,
  changes: { ...NO_CHANGES, ...changes },
});

const page = (entries: SyncLogEntry[], next: number | null = null): SyncLogPage => ({ entries, next_before: next });

const device = (protocol: SyncDevice["protocol"]): SyncDevice => ({
  id: 1,
  device_id: "dev-a",
  device_name: "Pixel",
  display_name: "",
  app_name: "",
  app_version: "",
  last_seen: "2026-12-07T14:25:00Z",
  last_event: "",
  last_status: "",
  last_message: "",
  protocol,
  cursor: 0,
  created_at: "2026-12-07T14:25:00Z",
});

const status = (overrides: Partial<SyncStatus> = {}): SyncStatus => ({
  last_synced_at: "2026-12-07T14:25:00Z",
  last_event_at: "2026-12-07T14:25:00Z",
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_device: "Pixel",
  last_message: "",
  data_size: 1,
  data_updated_at: null,
  seq: 4,
  ...overrides,
});

interface Props {
  keyValue: string;
  status: SyncStatus | null | undefined;
  devices: SyncDevice[];
  fetchedAt: number;
}

const mountHistory = async (overrides: Partial<Props> = {}) => {
  const props = reactive<Props>({ keyValue: "key1", status: status(), devices: [device("v2")], fetchedAt: NOW, ...overrides });
  mountWithProviders(KeySyncHistory, props);
  await flushPromises();
  return props;
};

const section = (): HTMLElement => {
  const heading = [...document.querySelectorAll("h3")].find((h) => h.textContent?.trim() === "Sync history");
  const container = heading?.closest<HTMLElement>("div.border-t");
  if (!container) throw new Error("No Sync history section");
  return container;
};

const rows = (): HTMLElement[] => [...section().querySelectorAll<HTMLElement>("li")];

const rowText = (row: HTMLElement): string => {
  const walker = document.createTreeWalker(row, NodeFilter.SHOW_TEXT);
  const pieces: string[] = [];
  while (walker.nextNode()) {
    const piece = walker.currentNode.textContent?.replace(/\s+/g, " ").trim();
    if (piece) pieces.push(piece);
  }
  return pieces.join(" ");
};

const buttonLabels = (): (string | undefined)[] =>
  [...section().querySelectorAll("button")].map((button) => button.textContent?.trim());

const filterGroup = (): HTMLElement => {
  const group = section().querySelector<HTMLElement>("[role='group'][aria-label='Syncs to show']");
  if (!group) throw new Error("No filter group");
  return group;
};

const chooseFilter = async (label: string) => {
  findButton(label, filterGroup()).click();
  await flushPromises();
};

const note = (): HTMLElement | null => section().querySelector<HTMLElement>("[role='note']");

describe("KeySyncHistory", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    sync.log.mockReset();
  });

  it("lists syncs newest first with their time, device, sentence, detail and duration", async () => {
    sync.log.mockResolvedValue(
      page([
        entry(3, { duration_ms: 3210 }, { chapters_changed: 12, chapters_read: 12, manga_added: 2, history_changed: 1 }),
        entry(2, { device_name: "Kitchen tablet", started_at: new Date(2026, 11, 6, 22, 31).toISOString() }),
        entry(1, { status: "failed", message: "Server answered 413", started_at: new Date(2026, 11, 2, 9, 4).toISOString() }),
      ]),
    );

    await mountHistory();

    expect(rows().map(rowText)).toEqual([
      "14:25 today Pixel sent 15 changes 12 chapters read · 2 manga added Took 3.2 s",
      "Yesterday 22:31 Kitchen tablet was already up to date Took 8 ms",
      "2 December 2026 at 09:04 Pixel could not sync: the upload was over the size limit Took 8 ms",
    ]);
    const time = rows()[0]?.querySelector("time");
    expect(time?.getAttribute("datetime")).toBe(new Date(2026, 11, 7, 14, 25).toISOString());
    expect(sync.log).toHaveBeenCalledExactlyOnceWith("key1", { filter: "all" });
  });

  it("offers the three filters with All chosen", async () => {
    sync.log.mockResolvedValue(page([entry(1)]));

    await mountHistory();

    const buttons = [...filterGroup().querySelectorAll("button")];
    expect(buttons.map((button) => button.textContent?.trim())).toEqual(["All", "With changes", "Failed"]);
    expect(buttons.map((button) => button.getAttribute("aria-checked") ?? button.getAttribute("aria-pressed"))).toEqual([
      "true",
      "false",
      "false",
    ]);
  });

  it("asks the server again when the filter changes", async () => {
    sync.log.mockImplementation((_key: string, { filter }: { filter: SyncLogFilter }) =>
      Promise.resolve(filter === "failed" ? page([entry(7, { status: "error" })]) : page([entry(8), entry(7, { status: "error" })])),
    );
    await mountHistory();

    await chooseFilter("Failed");

    expect(sync.log).toHaveBeenLastCalledWith("key1", { filter: "failed" });
    expect(rows().map(rowText)).toEqual(["14:25 today Pixel could not sync Took 8 ms"]);

    await chooseFilter("With changes");

    expect(sync.log).toHaveBeenLastCalledWith("key1", { filter: "changes" });
  });

  it("appends earlier syncs and moves focus to the first of them", async () => {
    sync.log.mockImplementation((_key: string, { before }: { before?: number }) =>
      Promise.resolve(before === 2 ? page([entry(1, { device_name: "Old phone" })]) : page([entry(3), entry(2)], 2)),
    );
    await mountHistory();
    expect(rows()).toHaveLength(2);

    findButton("Show earlier syncs", section()).click();
    await flushPromises();

    expect(sync.log).toHaveBeenLastCalledWith("key1", { filter: "all", before: 2 });
    expect(rows()).toHaveLength(3);
    expect(rowText(rows()[2] ?? document.body)).toContain("Old phone");
    expect(document.activeElement).toBe(rows()[2]);
    expect(buttonLabels()).not.toContain("Show earlier syncs");
  });

  it("says so when earlier syncs cannot be loaded and keeps the rows", async () => {
    sync.log.mockImplementation((_key: string, { before }: { before?: number }) =>
      before ? Promise.reject(new ApiError("boom", 500)) : Promise.resolve(page([entry(3), entry(2)], 2)),
    );
    await mountHistory();

    findButton("Show earlier syncs", section()).click();
    await flushPromises();

    expect(document.body.textContent).toContain("Could not load earlier syncs. Try again.");
    expect(rows()).toHaveLength(2);
    expect(buttonLabels()).toContain("Show earlier syncs");
  });

  it("has no button for earlier syncs on the last page", async () => {
    sync.log.mockResolvedValue(page([entry(1)]));

    await mountHistory();

    expect(buttonLabels()).not.toContain("Show earlier syncs");
  });

  it("says when there are no syncs yet", async () => {
    sync.log.mockResolvedValue(page([]));

    await mountHistory();

    expect(section().textContent).toContain("No syncs yet.");
    expect(rows()).toHaveLength(0);
  });

  it("says when a filter matches nothing", async () => {
    sync.log.mockImplementation((_key: string, { filter }: { filter: SyncLogFilter }) =>
      Promise.resolve(filter === "all" ? page([entry(1)]) : page([])),
    );
    await mountHistory();

    await chooseFilter("Failed");

    expect(section().textContent).toContain("No matching syncs.");
    expect(section().textContent).not.toContain("No syncs yet.");
  });

  it("shows a load error that can be retried", async () => {
    sync.log.mockRejectedValueOnce(new ApiError("boom", 500));
    sync.log.mockResolvedValue(page([entry(1)]));
    await mountHistory();
    expect(section().textContent).toContain("Could not load the sync history.");

    findButton("Try again", section()).click();
    await flushPromises();

    expect(rows()).toHaveLength(1);
    expect(section().textContent).not.toContain("Could not load the sync history.");
  });

  it("shows a loading state before the first page arrives", async () => {
    sync.log.mockReturnValue(new Promise(() => {}));

    await mountHistory();

    expect(section().querySelector("[aria-busy='true']")?.textContent).toContain("Loading sync history");
  });

  it("notes that devices on the older method are not listed", async () => {
    sync.log.mockResolvedValue(page([entry(1)]));

    await mountHistory({ devices: [device("v2"), device("v1")] });

    expect(note()?.textContent?.trim()).toBe("Devices on the older sync method are not listed. Update the app on them.");
    expect(note()?.hasAttribute("aria-live")).toBe(false);
    expect(rows()).toHaveLength(1);
  });

  it("has no note when every device uses the newer method", async () => {
    sync.log.mockResolvedValue(page([entry(1)]));

    await mountHistory();

    expect(note()).toBeNull();
  });

  it("shows only the note for a key whose devices all use the older method", async () => {
    sync.log.mockResolvedValue(page([]));

    await mountHistory({ devices: [device("v1")] });

    expect(note()).not.toBeNull();
    expect(section().textContent).not.toContain("No syncs yet.");
  });

  it("keeps the empty text beside the note when a newer device has not synced yet", async () => {
    sync.log.mockResolvedValue(page([]));

    await mountHistory({ devices: [device("v1"), device("v2")] });

    expect(note()).not.toBeNull();
    expect(section().textContent).toContain("No syncs yet.");
  });

  it("loads the history again when the key's status changes", async () => {
    sync.log.mockResolvedValue(page([entry(1)]));
    const props = await mountHistory();
    expect(sync.log).toHaveBeenCalledTimes(1);

    sync.log.mockResolvedValue(page([entry(2, { device_name: "Kitchen tablet" }), entry(1)]));
    props.status = status({ last_event_at: "2026-12-07T14:59:00Z", seq: 5 });
    await flushPromises();

    expect(sync.log).toHaveBeenCalledTimes(2);
    expect(rows()).toHaveLength(2);
  });

  it("does not load twice when the status arrives after the history", async () => {
    sync.log.mockResolvedValue(page([entry(1)]));
    const props = await mountHistory({ status: undefined });

    props.status = status();
    await flushPromises();

    expect(sync.log).toHaveBeenCalledTimes(1);
  });
});
