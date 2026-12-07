import { describe, expect, it } from "vitest";
import sharedCases from "./syncHistory.cases.json";
import {
  formatSyncDuration,
  hasNewSyncHistory,
  hasOlderMethodDevice,
  hasOnlyOlderMethodDevices,
  isSyncLogFilter,
  syncActivityStamp,
  syncDetail,
  syncDeviceLabel,
  syncHistoryEmptyText,
  syncSentence,
} from "./syncHistoryModel";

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

const entry = (overrides: Partial<SyncLogEntry> = {}, changes: Partial<SyncChanges> = {}): SyncLogEntry => ({
  id: 1,
  device_id: "dev-a",
  device_name: "Pixel",
  protocol: "v2",
  kind: "delta",
  status: "success",
  message: "",
  started_at: "2026-12-07T14:25:00Z",
  finished_at: "2026-12-07T14:25:00.008Z",
  duration_ms: 8,
  uploaded_items: 0,
  sent_items: 0,
  bytes_received: 0,
  ...overrides,
  changes: { ...NO_CHANGES, ...changes },
});

describe("syncSentence", () => {
  it.each([
    {
      name: "counts every applied change",
      entry: entry({}, { chapters_changed: 12, chapters_read: 12, manga_added: 2, history_changed: 1 }),
      want: "sent 15 changes",
    },
    { name: "uses the singular for one change", entry: entry({}, { categories_changed: 1, categories_renamed: 1 }), want: "sent 1 change" },
    { name: "counts removals and other kinds", entry: entry({}, { manga_removed: 1, other_changed: 3 }), want: "sent 4 changes" },
    { name: "says so when nothing moved either way", entry: entry(), want: "was already up to date" },
    { name: "counts what came back when nothing was sent", entry: entry({ sent_items: 12 }), want: "received 12 changes" },
    { name: "uses the singular for one received change", entry: entry({ sent_items: 1 }), want: "received 1 change" },
    { name: "prefers what the device sent over what it received", entry: entry({ sent_items: 4 }, { manga_added: 1 }), want: "sent 1 change" },
    {
      name: "names a full sync",
      entry: entry({ kind: "full", uploaded_items: 950, sent_items: 900 }, { manga_added: 3 }),
      want: "uploaded its whole library",
    },
    {
      name: "says a full sync that uploaded nothing downloaded the library",
      entry: entry({ kind: "full", sent_items: 900 }),
      want: "downloaded the whole library",
    },
    {
      name: "reads a full sync with nothing either way as up to date",
      entry: entry({ kind: "full" }),
      want: "was already up to date",
    },
    {
      name: "explains a failure it recognises",
      entry: entry({ status: "failed", message: "Server answered 413" }),
      want: "could not sync: the upload was over the size limit",
    },
    { name: "keeps an unrecognised failure short", entry: entry({ status: "failed", message: "java.lang.Weird" }), want: "could not sync" },
    { name: "treats an error like a failure", entry: entry({ status: "error", message: "" }), want: "could not sync" },
    { name: "names a cancelled sync", entry: entry({ status: "cancelled" }, { manga_added: 1 }), want: "cancelled the sync" },
    { name: "says when a started sync never got to merge", entry: entry({ status: "unreported" }), want: "did not finish" },
    {
      name: "reads an unreported sync that merged like a finished one",
      entry: entry({ status: "unreported", uploaded_items: 3, bytes_received: 90 }, { manga_added: 1 }),
      want: "sent 1 change",
    },
    {
      name: "does not claim the whole library for a full sync that never reported its end",
      entry: entry({ status: "unreported", kind: "full", uploaded_items: 3 }, { manga_added: 1 }),
      want: "uploaded part of its library",
    },
    {
      name: "reads an unreported sync that only received like a finished one",
      entry: entry({ status: "unreported", sent_items: 4, bytes_received: 20 }),
      want: "received 4 changes",
    },
    {
      name: "reads an unreported sync that merged nothing new as up to date",
      entry: entry({ status: "unreported", bytes_received: 20 }),
      want: "was already up to date",
    },
  ])("$name", ({ entry: row, want }) => {
    expect(syncSentence(row)).toBe(want);
  });
});

describe("syncDetail", () => {
  it.each([
    { name: "is empty when there is nothing to list", entry: entry(), want: "" },
    {
      name: "lists every count in reading order",
      entry: entry(
        {},
        {
          chapters_read: 12,
          manga_added: 2,
          manga_removed: 1,
          chapters_added: 3,
          categories_added: 1,
          categories_renamed: 1,
          categories_removed: 1,
        },
      ),
      want: "12 chapters read · 2 manga added · 1 manga removed · 3 chapters added · 1 category added · 1 category renamed · 1 category removed",
    },
    { name: "uses singular forms", entry: entry({}, { chapters_read: 1, chapters_added: 1 }), want: "1 chapter read · 1 chapter added" },
    { name: "uses plural forms", entry: entry({}, { categories_added: 2, categories_renamed: 3, categories_removed: 4 }), want: "2 categories added · 3 categories renamed · 4 categories removed" },
    { name: "groups large numbers", entry: entry({}, { chapters_added: 12345 }), want: "12,345 chapters added" },
    { name: "leaves out counts it has no words for", entry: entry({}, { manga_changed: 4, history_changed: 2, other_changed: 9 }), want: "" },
    {
      name: "notes what a full sync already had",
      entry: entry({ kind: "full", uploaded_items: 500 }, { manga_added: 2 }),
      want: "2 manga added · the rest was already here",
    },
    {
      name: "says a full sync brought nothing new",
      entry: entry({ kind: "full", uploaded_items: 500 }),
      want: "everything was already here",
    },
    {
      name: "adds nothing when a full sync was all new",
      entry: entry({ kind: "full", uploaded_items: 3 }, { manga_added: 1, chapters_added: 2 }),
      want: "1 manga added · 2 chapters added",
    },
    { name: "adds nothing to an empty full sync", entry: entry({ kind: "full" }), want: "" },
    {
      name: "never claims everything was here when a full sync changed chapters",
      entry: entry({ kind: "full", uploaded_items: 500 }, { chapters_changed: 4 }),
      want: "",
    },
    {
      name: "never claims everything was here when a full sync changed history",
      entry: entry({ kind: "full", uploaded_items: 500 }, { history_changed: 2 }),
      want: "",
    },
    {
      name: "notes the rest beside counts when other kinds changed too",
      entry: entry({ kind: "full", uploaded_items: 500 }, { manga_added: 1, chapters_changed: 4 }),
      want: "1 manga added · the rest was already here",
    },
    {
      name: "leaves the note off a full sync that failed",
      entry: entry({ kind: "full", status: "failed", uploaded_items: 500 }, { manga_added: 1 }),
      want: "1 manga added",
    },
    {
      name: "leaves the note off a full sync that never reported its end",
      entry: entry({ kind: "full", status: "unreported", uploaded_items: 500 }),
      want: "",
    },
    {
      name: "leaves the note off a cancelled full sync",
      entry: entry({ kind: "full", status: "cancelled", uploaded_items: 500 }),
      want: "",
    },
    { name: "keeps the counts of a sync that did not finish", entry: entry({ status: "unreported" }, { chapters_read: 2 }), want: "2 chapters read" },
  ])("$name", ({ entry: row, want }) => {
    expect(syncDetail(row)).toBe(want);
  });
});

describe("the cases shared with the server's notifications", () => {
  it.each(sharedCases.changes)("lists the changes: $name", ({ changes, line }) => {
    expect(syncDetail(entry({}, changes))).toBe(line);
  });

  it.each(sharedCases.durations)("formats $ms ms as $text", ({ ms, text }) => {
    expect(formatSyncDuration(ms)).toBe(text);
  });
});

describe("syncDeviceLabel", () => {
  it("shows the name the server resolved", () => {
    expect(syncDeviceLabel(entry({ device_name: "Kitchen tablet" }))).toBe("Kitchen tablet");
  });

  it("falls back for a device that never gave a name", () => {
    expect(syncDeviceLabel(entry({ device_name: "  " }))).toBe("A device");
  });
});

describe("formatSyncDuration", () => {
  it.each([
    [0, "0 ms"],
    [8, "8 ms"],
    [999, "999 ms"],
    [1000, "1.0 s"],
    [3210, "3.2 s"],
    [59_940, "59.9 s"],
    [60_000, "1 min"],
    [61_000, "1 min 1 s"],
    [125_000, "2 min 5 s"],
    [-5, "0 ms"],
  ])("formats %d ms as %s", (milliseconds, want) => {
    expect(formatSyncDuration(milliseconds)).toBe(want);
  });
});

describe("hasOlderMethodDevice", () => {
  const device = (protocol: SyncDevice["protocol"]): SyncDevice => ({
    id: 1,
    device_id: "d",
    device_name: "",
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

  it("is true when any device uses the older method", () => {
    expect(hasOlderMethodDevice([device("v2"), device("v1")])).toBe(true);
  });

  it("is false for new-method, unknown and no devices", () => {
    expect(hasOlderMethodDevice([device("v2"), device("")])).toBe(false);
    expect(hasOlderMethodDevice([])).toBe(false);
  });

  it("knows a key whose every device uses the older method", () => {
    expect(hasOnlyOlderMethodDevices([device("v1"), device("v1")])).toBe(true);
    expect(hasOnlyOlderMethodDevices([device("v1"), device("v2")])).toBe(false);
    expect(hasOnlyOlderMethodDevices([device("v1"), device("")])).toBe(false);
    expect(hasOnlyOlderMethodDevices([])).toBe(false);
  });
});

describe("syncHistoryEmptyText", () => {
  it("tells an unfiltered empty list from a filter with no matches", () => {
    expect(syncHistoryEmptyText("all")).toBe("No syncs yet.");
    expect(syncHistoryEmptyText("changes")).toBe("No matching syncs.");
    expect(syncHistoryEmptyText("failed")).toBe("No matching syncs.");
  });
});

describe("isSyncLogFilter", () => {
  it("accepts the three filters and nothing else", () => {
    expect(["all", "changes", "failed"].every(isSyncLogFilter)).toBe(true);
    expect([undefined, "", "everything", 3].some(isSyncLogFilter)).toBe(false);
  });
});

describe("syncActivityStamp", () => {
  const status = (overrides: Partial<SyncStatus>): SyncStatus => ({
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

  it("is unknown while the status is loading", () => {
    expect(syncActivityStamp(undefined)).toBeUndefined();
  });

  it("changes when a device reports, syncs or moves the library", () => {
    const before = syncActivityStamp(status({}));
    expect(syncActivityStamp(status({}))).toBe(before);
    expect(syncActivityStamp(status({ last_event_at: "2026-12-07T14:26:00Z" }))).not.toBe(before);
    expect(syncActivityStamp(status({ last_synced_at: "2026-12-07T14:26:00Z" }))).not.toBe(before);
    expect(syncActivityStamp(status({ seq: 5 }))).not.toBe(before);
    expect(syncActivityStamp(null)).not.toBe(before);
  });
});

describe("hasNewSyncHistory", () => {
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

  it.each([
    { name: "the first status to arrive", previous: undefined, current: status(), want: false },
    { name: "an unchanged status", previous: status(), current: status(), want: false },
    { name: "activity while nothing is syncing", previous: status(), current: status({ seq: 5 }), want: true },
    { name: "a status that disappears", previous: status(), current: null, want: true },
    { name: "a sync starting", previous: status(), current: status({ syncing: 1, seq: 5 }), want: false },
    { name: "activity while a sync runs", previous: status({ syncing: 1 }), current: status({ syncing: 1, seq: 5 }), want: false },
    { name: "the last sync ending", previous: status({ syncing: 1 }), current: status({ syncing: 0 }), want: true },
    { name: "one of two syncs ending", previous: status({ syncing: 2 }), current: status({ syncing: 1 }), want: true },
  ])("$name: $want", ({ previous, current, want }) => {
    expect(hasNewSyncHistory(previous, current)).toBe(want);
  });
});
