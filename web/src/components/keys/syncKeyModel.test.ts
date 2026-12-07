import { describe, expect, it } from "vitest";
import {
  HEALTH_PILLS,
  STALE_SYNC_MS,
  backupEmptyText,
  backupIntro,
  backupPendingNote,
  backupSchedule,
  backupAnnouncement,
  backupTimeLabel,
  nextBackupProgress,
  appLine,
  deviceDetail,
  deviceName,
  deviceStates,
  deviceLagCounts,
  deviceSummary,
  keyHealth,
  lagSummary,
  libraryCounts,
  olderMethodNotice,
  shownDeviceName,
  statusRefetchInterval,
  statusSummary,
  visibleDevices,
} from "./syncKeyModel";

const NOW = Date.parse("2026-12-06T12:00:00Z");
const minutesAgo = (minutes: number) => new Date(NOW - minutes * 60_000).toISOString();
const minutesAhead = (minutes: number) => new Date(NOW + minutes * 60_000).toISOString();

const status = (extra: Partial<SyncStatus> = {}): SyncStatus => ({
  last_synced_at: minutesAgo(2),
  last_event_at: minutesAgo(2),
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_device: "Pixel 9",
  last_message: "",
  last_protocol: "v2",
  data_size: 1024,
  data_updated_at: minutesAgo(14),
  seq: 12,
  history_limit: 10,
  payload_interval_seconds: 900,
  payload_due_at: null,
  ...extra,
});

const device = (extra: Partial<SyncDevice> = {}): SyncDevice => ({
  id: 1,
  device_id: "pixel-9",
  device_name: "Pixel 9",
  display_name: "",
  app_name: "",
  app_version: "",
  last_seen: minutesAgo(2),
  last_event: "",
  last_status: "",
  last_message: "",
  protocol: "v2",
  cursor: 12,
  created_at: minutesAgo(60),
  ...extra,
});

describe("keyHealth", () => {
  it.each([
    [null, "not-used"],
    [status(), "in-sync"],
    [status({ last_status: "running", last_event_at: minutesAgo(2) }), "syncing"],
    [status({ last_status: "error" }), "failed"],
    [status({ last_status: "cancelled" }), "cancelled"],
    [status({ last_status: "", last_synced_at: null, last_event_at: null }), "not-used"],
    [status({ last_status: "", last_synced_at: null, last_event_at: null, syncing: 0 }), "not-used"],
    [status({ last_status: "", last_synced_at: null, last_event_at: null, syncing: 1 }), "syncing"],
    [status({ last_status: "error", syncing: 1 }), "syncing"],
    [status({ last_status: "running", last_event_at: minutesAgo(31), syncing: 1 }), "syncing"],
  ] as const)("maps %o to %s", (input, health) => {
    expect(keyHealth(input, NOW)).toBe(health);
  });

  it("calls a sync with no closing event after 30 minutes unfinished", () => {
    const running = status({ last_status: "running", last_event_at: minutesAgo(31) });

    expect(keyHealth(running, NOW)).toBe("stalled");
  });

  it("treats a status it does not know as unavailable instead of throwing", () => {
    const unknown = { ...status(), last_status: "paused" } as unknown as SyncStatus;

    expect(keyHealth(unknown, NOW)).toBe("unavailable");
  });

  it("has a pill for every health, secondary for the uncertain ones", () => {
    expect(HEALTH_PILLS.stalled).toEqual({ label: "Sync stalled", tone: "secondary" });
    expect(HEALTH_PILLS.unavailable).toEqual({ label: "Status unavailable", tone: "secondary" });
    expect(HEALTH_PILLS.syncing).toEqual({ label: "Syncing", tone: "info" });
  });
});

describe("statusRefetchInterval", () => {
  it("retries slowly after a failed load", () => {
    expect(statusRefetchInterval(undefined, true, NOW)).toBe(30_000);
  });

  it("polls quickly while a sync runs", () => {
    const running = status({ last_status: "running", last_event_at: minutesAgo(1) });

    expect(statusRefetchInterval(running, false, NOW)).toBe(5_000);
  });

  it("polls quickly while the server counts a sync in progress", () => {
    expect(statusRefetchInterval(status({ last_status: "error", syncing: 1 }), false, NOW)).toBe(5_000);
  });

  it("falls back to the slow check for a run that went quiet", () => {
    const stale = status({ last_status: "running", last_event_at: minutesAgo(31) });

    expect(statusRefetchInterval(stale, false, NOW)).toBe(60_000);
  });

  it("waits for a due backup, at most a minute at a time", () => {
    expect(statusRefetchInterval(status({ payload_due_at: minutesAhead(10) }), false, NOW)).toBe(60_000);
    expect(statusRefetchInterval(status({ payload_due_at: minutesAhead(0.5) }), false, NOW)).toBe(30_000);
  });

  it("polls quickly while an overdue backup is built", () => {
    expect(statusRefetchInterval(status({ payload_due_at: minutesAgo(1) }), false, NOW)).toBe(5_000);
  });

  it("checks a settled or unused key once a minute so a new sync shows up", () => {
    expect(statusRefetchInterval(status(), false, NOW)).toBe(60_000);
    expect(statusRefetchInterval(null, false, NOW)).toBe(60_000);
  });

  it("uses a 30-minute threshold for an unfinished sync", () => {
    expect(STALE_SYNC_MS).toBe(30 * 60_000);
  });
});

describe("statusSummary", () => {
  it("says when and where the key last synced", () => {
    expect(statusSummary(status(), "in-sync", [])).toEqual({
      before: "Last synced ",
      time: minutesAgo(2),
      after: " from Pixel 9",
    });
  });

  it("says when a running sync started", () => {
    const running = status({ last_status: "running", last_event_at: minutesAgo(2) });

    expect(statusSummary(running, "syncing", [])).toEqual({
      before: "Sync started ",
      time: minutesAgo(2),
      after: " from Pixel 9",
    });
  });

  it("does not date a sync by the previous one before its start is reported", () => {
    const finished = status({ last_status: "success", last_event_at: minutesAgo(30), syncing: 1 });

    expect(statusSummary(finished, "syncing", [])).toEqual({ before: "Syncing now", time: null, after: "" });
  });

  it("says an unfinished sync did not finish", () => {
    const stale = status({ last_status: "running", last_event_at: minutesAgo(40) });

    expect(statusSummary(stale, "stalled", [])).toEqual({
      before: "A sync started ",
      time: minutesAgo(40),
      after: " from Pixel 9 and did not finish",
    });
  });

  it("says which device tried to sync when one failed", () => {
    const failed = status({ last_status: "error", last_device: "Kindle", last_event_at: minutesAgo(5) });

    expect(statusSummary(failed, "failed", [])).toEqual({
      before: "Kindle tried to sync ",
      time: minutesAgo(5),
      after: "",
    });
  });

  it("names the device in the status by the name it was given", () => {
    const renamed = [device({ display_name: "Kitchen tablet" })];
    const failed = status({ last_status: "error", last_event_at: minutesAgo(5) });

    expect(statusSummary(status(), "in-sync", renamed).after).toBe(" from Kitchen tablet");
    expect(statusSummary(failed, "failed", renamed).before).toBe("Kitchen tablet tried to sync ");
  });

  it("explains how to start with a key that was never used", () => {
    expect(statusSummary(null, "not-used", []).before).toBe(
      "Connect a device to start syncing.",
    );
  });

  it("says the status could not be loaded", () => {
    expect(statusSummary(undefined, "unavailable", []).before).toBe(
      "Could not load the status. Retrying.",
    );
  });
});

describe("device names", () => {
  it.each([
    ["the name a user gave it", { display_name: "Kitchen tablet" }, "Kitchen tablet"],
    ["the name it reports", {}, "Pixel 9"],
    ["the legacy row's name", { device_id: "legacy", device_name: "" }, "Legacy device"],
    ["its ID when it reports no name", { device_name: "" }, "pixel-9"],
  ] as const)("shows %s", (_case, extra: Partial<SyncDevice>, shown) => {
    expect(deviceName(device(extra))).toBe(shown);
  });

  it("maps a name from the status to the name a user gave that device", () => {
    const devices = [device({ display_name: "Kitchen tablet" }), device({ id: 2, device_name: "Kindle" })];

    expect(shownDeviceName("Pixel 9", devices)).toBe("Kitchen tablet");
    expect(shownDeviceName("Kindle", devices)).toBe("Kindle");
  });

  it("keeps a reported name it cannot map to one device", () => {
    const twins = [device({ display_name: "Kitchen" }), device({ id: 2, display_name: "Bedroom" })];

    expect(shownDeviceName("Pixel 9", twins)).toBe("Pixel 9");
    expect(shownDeviceName("Unknown phone", twins)).toBe("Unknown phone");
    expect(shownDeviceName("", twins)).toBe("");
  });

  it("maps a name that two rows of one renamed device share", () => {
    const sameName = [device({ display_name: "Kitchen" }), device({ id: 2, display_name: "Kitchen" })];

    expect(shownDeviceName("Pixel 9", sameName)).toBe("Kitchen");
  });

  it.each([
    ["app and version", { app_name: "TachiyomiSY", app_version: "1.12.0" }, "TachiyomiSY 1.12.0"],
    ["app without a version", { app_name: "TachiyomiSY" }, "TachiyomiSY"],
    ["nothing when no app is reported", { app_version: "1.12.0" }, ""],
  ] as const)("describes the app as %s", (_case, extra: Partial<SyncDevice>, line) => {
    expect(appLine(device(extra))).toBe(line);
  });
});

describe("devices", () => {
  it("asks a device on the older sync method to update the app", () => {
    const old = device({ protocol: "v1", cursor: 0 });

    expect(deviceStates(old, [old], 12)).toEqual([
      { label: "Update the app", tone: "attention", title: "Uses the older sync method, which stops working in SyncYomi 2.0." },
    ]);
  });

  it("asks a device behind another one's app version to update next to its lag", () => {
    const behind = device({ app_name: "TachiyomiSY", app_version: "1.12.0" });
    const ahead = device({ id: 2, app_name: "TachiyomiSY", app_version: "1.12.1" });

    expect(deviceStates(behind, [ahead, behind], 12).map((state) => state.label)).toEqual([
      "Update the app",
      "Up to date",
    ]);
  });

  it("counts changes a device has not pulled yet", () => {
    expect(deviceStates(device({ cursor: 9 }), [], 12)).toEqual([
      {
        label: "3 changes behind",
        tone: "attention",
        title: "Server changes this device has not downloaded yet.",
      },
    ]);
  });

  it("says a device is syncing now in place of its lag", () => {
    expect(deviceStates(device({ cursor: 9 }), [], 12, true)).toEqual([{ label: "Syncing now", tone: "info" }]);
  });

  it("still asks a syncing device to update its app", () => {
    const behind = device({ app_name: "TachiyomiSY", app_version: "1.12.0" });
    const ahead = device({ id: 2, app_name: "TachiyomiSY", app_version: "1.12.1" });

    expect(deviceStates(behind, [ahead, behind], 12, true).map((state) => state.label)).toEqual([
      "Update the app",
      "Syncing now",
    ]);
  });

  it("marks a device that has everything as up to date", () => {
    expect(deviceStates(device(), [], 12)).toEqual([{ label: "Up to date", tone: "good" }]);
  });

  it("does not invent a lag for an event-only v1 row", () => {
    expect(deviceStates(device({ protocol: "v1", cursor: 0 }), [], 12).map((s) => s.label)).toEqual([
      "Update the app",
    ]);
  });

  it("summarises how many devices are current", () => {
    expect(deviceSummary([device(), device({ id: 2, cursor: 3 })], 12)).toBe("1 up to date · 1 behind");
  });

  it("counts current and lagging devices so other pages can add them up", () => {
    const devices = [device(), device({ id: 2, cursor: 3 }), device({ id: 3, protocol: "v1", cursor: 0 })];

    expect(deviceLagCounts(devices, 12)).toEqual({ upToDate: 1, behind: 1 });
    expect(lagSummary({ upToDate: 3, behind: 0 })).toBe("3 up to date");
    expect(lagSummary({ upToDate: 0, behind: 0 })).toBe("");
  });

  it("names the device ID and explains the legacy row", () => {
    expect(deviceDetail(device({ device_id: "abc123" }))).toEqual({ kind: "id", id: "abc123" });
    expect(deviceDetail(device({ device_id: "legacy", device_name: "" }))).toEqual({
      kind: "note",
      text: "Older apps without a device name share this row.",
    });
    expect(deviceDetail(device())).toEqual({ kind: "id", id: "pixel-9" });
    expect(deviceDetail(device({ device_id: "Pixel 9" }))).toBeNull();
    expect(deviceDetail(device({ device_id: "pixel-9", device_name: "", display_name: "Kitchen" }))).toEqual({
      kind: "id",
      id: "pixel-9",
    });
  });

  it("hides the legacy aggregate once a named device is tagged v1", () => {
    const devices = [device({ protocol: "v1", cursor: 0 }), device({ id: 2, device_id: "legacy", device_name: "", protocol: "v1" })];

    expect(visibleDevices(devices).map((d) => d.id)).toEqual([1]);
  });

  it("names the devices on the older sync method", () => {
    expect(olderMethodNotice(status(), [device({ protocol: "v1", cursor: 0 })])).toBe(
      "Pixel 9 uses the older sync method, which stops working in SyncYomi 2.0.",
    );
    expect(olderMethodNotice(status({ last_protocol: "v1" }), [])).toBe(
      "A device on this key uses the older sync method, which stops working in SyncYomi 2.0.",
    );
    expect(olderMethodNotice(status(), [device()])).toBeNull();
    expect(olderMethodNotice(status(), [device({ protocol: "v1", cursor: 0, display_name: "Old tablet" })])).toBe(
      "Old tablet uses the older sync method, which stops working in SyncYomi 2.0.",
    );
    expect(
      olderMethodNotice(status(), [
        device({ protocol: "v1", cursor: 0 }),
        device({ id: 2, device_id: "tab", device_name: "Old tablet", protocol: "v1", cursor: 0 }),
      ]),
    ).toBe("Pixel 9 and Old tablet use the older sync method, which stops working in SyncYomi 2.0.");
  });
});

describe("library", () => {
  it("counts manga, chapters and categories", () => {
    expect(libraryCounts(status({ manga_count: 8827, chapter_count: 601322, category_count: 14 }))).toEqual({
      manga: "8,827 manga",
      rest: "601,322 chapters · 14 categories",
    });
  });

  it("has no counts for a server or app that does not report them", () => {
    expect(libraryCounts(status())).toBeNull();
  });
});

describe("backups", () => {
  it("describes how often backups are made and how many are kept", () => {
    expect(backupIntro(status())).toBe(
      "Saved at most every 15 minutes after a change, keeping the last 10.",
    );
    expect(backupIntro(status({ payload_interval_seconds: undefined, history_limit: undefined }))).toBe(
      "Saved a few minutes after a change.",
    );
  });

  it("says when the next or first backup is due", () => {
    const due = backupSchedule(status({ payload_due_at: minutesAhead(12.5) }), NOW);
    const first = backupSchedule(status({ payload_due_at: minutesAhead(8.5), data_size: 0 }), NOW);
    const updating = backupSchedule(status({ payload_due_at: minutesAgo(1) }), NOW);
    const idle = backupSchedule(status(), NOW);

    expect(backupPendingNote(due)).toBe("Next backup in 13 minutes");
    expect(backupPendingNote(first)).toBe("First backup in 9 minutes");
    expect(backupPendingNote(updating)).toBe("Saving a backup…");
    expect(backupPendingNote(idle)).toBeNull();
    expect(backupAnnouncement(due)).toBe("Backup pending");
    expect(backupAnnouncement(updating)).toBe("Saving a backup");
    expect(backupAnnouncement(idle)).toBe("");
    expect(backupEmptyText(due)).toBe("First backup in 13 minutes.");
    expect(backupEmptyText(updating)).toBe("Saving the first backup…");
    expect(backupEmptyText(idle)).toBe("No backups yet.");
  });

  it("fills the wait for the next backup from empty to full", () => {
    const dueIn = (minutes: number) => status({ payload_due_at: minutesAhead(minutes) });

    expect(nextBackupProgress(dueIn(15), NOW)).toBe(0);
    expect(nextBackupProgress(dueIn(7.5), NOW)).toBeCloseTo(0.5);
    expect(nextBackupProgress(dueIn(13), NOW)).toBeCloseTo(2 / 15);
    expect(nextBackupProgress(dueIn(20), NOW)).toBe(0);
    expect(nextBackupProgress(status({ payload_due_at: minutesAgo(1) }), NOW)).toBe(1);
  });

  it("has no progress without a scheduled backup or a known interval", () => {
    expect(nextBackupProgress(status(), NOW)).toBeNull();
    expect(nextBackupProgress(status({ payload_due_at: minutesAhead(5), payload_interval_seconds: undefined }), NOW))
      .toBeNull();
    expect(nextBackupProgress(null, NOW)).toBeNull();
    expect(nextBackupProgress(undefined, NOW)).toBeNull();
  });

  it("names a backup by its day and time", () => {
    const now = new Date(2026, 11, 6, 14, 33).getTime();
    const at = (day: number, hours: number, minutes: number) =>
      new Date(2026, 11, day, hours, minutes).toISOString();

    expect(backupTimeLabel(at(6, 14, 19), now)).toBe("Today at 14:19");
    expect(backupTimeLabel(at(6, 0, 5), now)).toBe("Today at 00:05");
    expect(backupTimeLabel(at(5, 22, 31), now)).toBe("Yesterday at 22:31");
    expect(backupTimeLabel(at(4, 9, 15), now)).toBe("4 December 2026 at 09:15");
  });
});
