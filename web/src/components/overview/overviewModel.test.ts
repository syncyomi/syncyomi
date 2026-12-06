import { describe, expect, it } from "vitest";
import {
  SETUP_STEPS,
  activityNote,
  attentionItems,
  attentionTitle,
  backupTotals,
  deviceTotals,
  firstBackupNote,
  keyRowDetail,
  latestSync,
  libraryTotals,
  overviewStage,
  recentActivity,
  setupProgress,
  summaryTiles,
  type KeySnapshot,
} from "./overviewModel";

const NOW = Date.parse("2026-12-06T12:00:00Z");
const minutesAgo = (minutes: number) => new Date(NOW - minutes * 60_000).toISOString();
const minutesAhead = (minutes: number) => new Date(NOW + minutes * 60_000).toISOString();

const apiKey = (name: string, created = "2026-12-01T10:00:00Z"): APIKey => ({
  name,
  key: `${name}-secret`,
  scopes: [],
  created_at: new Date(created),
});

const status = (extra: Partial<SyncStatus> = {}): SyncStatus => ({
  last_synced_at: minutesAgo(2),
  last_event_at: minutesAgo(2),
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_device: "Pixel 9",
  last_message: "",
  last_protocol: "v2",
  data_size: 0,
  data_updated_at: null,
  seq: 12,
  manga_count: 0,
  payload_due_at: null,
  ...extra,
});

const device = (extra: Partial<SyncDevice> = {}): SyncDevice => ({
  id: 1,
  device_id: "pixel-9",
  device_name: "Pixel 9",
  last_seen: minutesAgo(2),
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_message: "",
  protocol: "v2",
  cursor: 12,
  created_at: minutesAgo(60),
  ...extra,
});

const snapshot = (name: string, extra: Partial<KeySnapshot> = {}): KeySnapshot => ({
  apiKey: apiKey(name),
  status: status(),
  statusPending: false,
  devices: [device()],
  devicesPending: false,
  devicesFailed: false,
  fetchedAt: NOW,
  ...extra,
});

const TOO_LARGE = "The upload is larger than the server's limit. Raise syncMaxBodySizeMB on the server.";

describe("overviewStage", () => {
  it("asks for a key when there is none", () => {
    expect(overviewStage([])).toEqual({ kind: "create-key" });
  });

  it("asks to connect a device while no key has a status yet", () => {
    const older = snapshot("phone", { apiKey: apiKey("phone", "2026-12-01T10:00:00Z"), status: null, devices: [] });
    const newer = snapshot("tablet", { apiKey: apiKey("tablet", "2026-12-02T10:00:00Z"), status: null, devices: [] });

    expect(overviewStage([older, newer])).toEqual({ kind: "connect-device", apiKey: newer.apiKey });
  });

  it("shows the overview once any key has synced", () => {
    expect(overviewStage([snapshot("phone", { status: null }), snapshot("family")])).toEqual({ kind: "overview" });
  });

  it("waits for statuses that are still loading before deciding", () => {
    expect(overviewStage([snapshot("phone", { status: null }), snapshot("family", { status: undefined, statusPending: true })])).toEqual({
      kind: "loading",
    });
  });

  it("shows the overview when a status could not be loaded rather than claiming nothing synced", () => {
    expect(overviewStage([snapshot("phone", { status: null }), snapshot("family", { status: undefined })])).toEqual({
      kind: "overview",
    });
  });
});

describe("attentionItems", () => {
  it("lists a key whose last sync failed with a plain explanation", () => {
    const failed = snapshot("family", {
      status: status({ last_status: "error", last_device: "Kindle", last_event_at: minutesAgo(300), last_message: TOO_LARGE }),
    });

    const items = attentionItems([snapshot("phone"), failed], NOW);

    expect(items).toEqual([
      {
        kind: "failed",
        apiKey: failed.apiKey,
        sentence: {
          before: 'The key "family" failed its last sync ',
          time: minutesAgo(300),
          after: ": the upload was bigger than the upload size limit.",
        },
      },
    ]);
  });

  it("lists a key whose status could not be loaded", () => {
    const missing = snapshot("tablet", { status: undefined });

    expect(attentionItems([missing], NOW)).toEqual([
      {
        kind: "unavailable",
        apiKey: missing.apiKey,
        sentence: { before: 'Could not load the status of the key "tablet". It will retry.', time: null, after: "" },
      },
    ]);
  });

  it("counts the keys in its heading", () => {
    expect(attentionTitle(1)).toBe("1 key needs attention");
    expect(attentionTitle(3)).toBe("3 keys need attention");
  });

  it("is empty when every key is fine or still loading", () => {
    expect(attentionItems([snapshot("phone"), snapshot("new", { status: undefined, statusPending: true })], NOW)).toEqual([]);
  });
});

describe("summary tiles", () => {
  it("finds the most recent sync across keys with its device and key", () => {
    const snapshots = [
      snapshot("phone", { status: status({ last_synced_at: minutesAgo(30), last_device: "Galaxy Tab" }) }),
      snapshot("family", { status: status({ last_synced_at: minutesAgo(2), last_device: "Pixel 9" }) }),
      snapshot("unused", { status: null }),
    ];

    expect(latestSync(snapshots)).toEqual({ at: minutesAgo(2), device: "Pixel 9", keyName: "family" });
    expect(latestSync([snapshot("unused", { status: null })])).toBeNull();
  });

  it("shows the last successful upload, not a later failed attempt, and names no device it cannot vouch for", () => {
    const snapshots = [
      snapshot("phone", { status: status({ last_synced_at: minutesAgo(30), last_device: "Galaxy Tab" }) }),
      snapshot("family", {
        status: status({
          last_synced_at: minutesAgo(10),
          last_event_at: minutesAgo(1),
          last_status: "error",
          last_event: "SYNC_FAILED",
          last_device: "Kindle",
        }),
      }),
    ];

    expect(latestSync(snapshots)).toEqual({ at: minutesAgo(10), device: "", keyName: "family" });
  });

  it("ignores a key whose only attempt failed", () => {
    const snapshots = [
      snapshot("phone", { status: status({ last_synced_at: minutesAgo(30), last_device: "Galaxy Tab" }) }),
      snapshot("family", { status: status({ last_synced_at: null, last_status: "error", last_event_at: minutesAgo(1) }) }),
    ];

    expect(latestSync(snapshots)).toEqual({ at: minutesAgo(30), device: "Galaxy Tab", keyName: "phone" });
  });

  it("counts devices across keys with the same lag rule as the keys page", () => {
    const snapshots = [
      snapshot("phone", { devices: [device(), device({ id: 2, cursor: 3 })] }),
      snapshot("family", { devices: [device({ id: 3 })] }),
    ];

    expect(deviceTotals(snapshots)).toEqual({ count: 3, behind: 1, summary: "2 up to date · 1 behind" });
  });

  it("counts only the keys whose devices loaded", () => {
    expect(deviceTotals([snapshot("phone"), snapshot("family", { devices: undefined, devicesFailed: true })])).toEqual({
      count: 1,
      behind: 0,
      summary: "1 up to date",
    });
  });

  it("adds up the manga of the keys that report a count", () => {
    const snapshots = [
      snapshot("phone", { status: status({ manga_count: 8827 }) }),
      snapshot("family", { status: status({ manga_count: 313 }) }),
      snapshot("old", { status: status({ manga_count: 0 }) }),
    ];

    expect(libraryTotals(snapshots)).toEqual({ manga: 9140, keysInUse: 2 });
    expect(libraryTotals([snapshot("old")])).toBeNull();
  });

  it("adds up the current backup of each key and says when the soonest next one is due", () => {
    const snapshots = [
      snapshot("phone", { status: status({ data_size: 70 * 1024 ** 2, payload_due_at: minutesAhead(13) }) }),
      snapshot("family", { status: status({ data_size: 30 * 1024 ** 2, payload_due_at: minutesAhead(40) }) }),
    ];

    expect(backupTotals(snapshots, NOW)).toEqual({ bytes: 100 * 1024 ** 2, keys: 2, next: "next in 13 minutes" });
  });

  it("says a backup is being saved when one is already due", () => {
    const snapshots = [snapshot("phone", { status: status({ data_size: 10, payload_due_at: minutesAgo(1) }) })];

    expect(backupTotals(snapshots, NOW)?.next).toBe("updating now");
  });

  it("has no backup total before anything is stored", () => {
    expect(backupTotals([snapshot("phone", { status: null })], NOW)).toBeNull();
  });

  it("says when the first backup is due before anything is stored", () => {
    const due = [snapshot("phone", { status: status({ payload_due_at: minutesAhead(4) }) })];
    const saving = [snapshot("phone", { status: status({ payload_due_at: minutesAgo(1) }) })];

    expect(firstBackupNote(due, NOW)).toBe("The first is saved in 4 minutes.");
    expect(firstBackupNote(saving, NOW)).toBe("The first is being saved now.");
    expect(firstBackupNote([snapshot("phone")], NOW)).toBe("The first is saved a few minutes after a sync.");
  });
});

describe("keyRowDetail", () => {
  it("counts devices and manga", () => {
    const row = snapshot("phone", { status: status({ manga_count: 8827 }), devices: [device(), device({ id: 2 }), device({ id: 3 })] });

    expect(keyRowDetail(row, "in-sync")).toBe("3 devices · 8,827 manga");
  });

  it("leaves out a manga count the server does not have", () => {
    expect(keyRowDetail(snapshot("phone"), "in-sync")).toBe("1 device");
  });

  it("says no device has used a key that is not used yet", () => {
    expect(keyRowDetail(snapshot("e-reader", { status: null, devices: [] }), "not-used")).toBe("No device has used it");
  });
});

describe("recentActivity", () => {
  it("describes each device's last reported sync, newest first", () => {
    const snapshots = [
      snapshot("phone", {
        devices: [
          device({ id: 1, device_name: "Pixel 9", last_seen: minutesAgo(2) }),
          device({ id: 2, device_id: "tab", device_name: "Galaxy Tab S9", last_seen: minutesAgo(180), last_status: "cancelled" }),
        ],
      }),
      snapshot("family", {
        devices: [
          device({ id: 3, device_id: "kindle", device_name: "Kindle", last_seen: minutesAgo(300), last_status: "error", last_message: TOO_LARGE }),
        ],
      }),
    ];

    expect(recentActivity(snapshots, NOW)).toEqual([
      { id: 1, text: "Pixel 9 synced to phone", at: minutesAgo(2), detail: "", failed: false },
      { id: 2, text: "Galaxy Tab S9 cancelled a sync to phone", at: minutesAgo(180), detail: "", failed: false },
      {
        id: 3,
        text: "Kindle failed to sync to family",
        at: minutesAgo(300),
        detail: "the upload was bigger than the upload size limit",
        failed: true,
      },
    ]);
  });

  it("only says a sync is running while it is recent", () => {
    const snapshots = [
      snapshot("phone", {
        devices: [
          device({ id: 1, last_status: "running", last_seen: minutesAgo(1) }),
          device({ id: 2, device_id: "b", device_name: "Old tablet", last_status: "running", last_seen: minutesAgo(90) }),
        ],
      }),
    ];

    expect(recentActivity(snapshots, NOW).map((line) => line.text)).toEqual([
      "Pixel 9 is syncing to phone",
      "Old tablet started a sync to phone that did not finish",
    ]);
  });

  it("says only that a device connected when it reported no sync event", () => {
    const snapshots = [snapshot("phone", { devices: [device({ last_event: "", last_status: "" })] })];

    expect(recentActivity(snapshots, NOW).map((line) => line.text)).toEqual(["Pixel 9 connected to phone"]);
  });

  it("keeps the eight newest lines", () => {
    const devices = Array.from({ length: 10 }, (_, index) =>
      device({ id: index + 1, device_id: `d${index}`, device_name: `Device ${index}`, last_seen: minutesAgo(index) }),
    );

    const lines = recentActivity([snapshot("phone", { devices })], NOW);

    expect(lines).toHaveLength(8);
    expect(lines[0]?.text).toBe("Device 0 synced to phone");
  });
});

describe("summaryTiles", () => {
  const tile = (tiles: ReturnType<typeof summaryTiles>, label: string) => tiles.find((candidate) => candidate.label === label);

  it("builds the four tiles in order", () => {
    const snapshots = [
      snapshot("phone", { status: status({ manga_count: 40, data_size: 2048, payload_due_at: minutesAhead(5) }) }),
    ];

    expect(summaryTiles(snapshots, NOW)).toEqual([
      { label: "Last sync", loading: false, time: minutesAgo(2), value: "", detail: 'Pixel 9 on "phone"', badge: "" },
      { label: "Devices", loading: false, time: null, value: "1", detail: "1 up to date", badge: "" },
      { label: "Libraries", loading: false, time: null, value: "40 manga", detail: "across 1 key in use", badge: "" },
      { label: "Server backups", loading: false, time: null, value: "2.0 KB", detail: "across 1 key · next in 5 minutes", badge: "" },
    ]);
  });

  it("shows no partial sums while any status is still loading", () => {
    const tiles = summaryTiles([snapshot("phone"), snapshot("family", { status: undefined, statusPending: true })], NOW);

    expect(tiles.filter((candidate) => candidate.loading).map((candidate) => candidate.label)).toEqual([
      "Last sync",
      "Devices",
      "Libraries",
      "Server backups",
    ]);
  });

  it("badges the devices tile with how many devices are behind", () => {
    const snapshots = [
      snapshot("phone", { devices: [device(), device({ id: 2, cursor: 3 })] }),
      snapshot("family", { devices: [device({ id: 3, cursor: 1 })] }),
    ];

    const tiles = summaryTiles(snapshots, NOW);

    expect(tile(tiles, "Devices")?.badge).toBe("2 behind");
    expect(tiles.filter((candidate) => candidate.label !== "Devices").map((candidate) => candidate.badge)).toEqual(["", "", ""]);
  });

  it("gives no badge while the devices are loading", () => {
    const tiles = summaryTiles([snapshot("phone", { devices: undefined, devicesPending: true })], NOW);

    expect(tile(tiles, "Devices")?.badge).toBe("");
  });

  it("waits for every key's devices before counting them", () => {
    expect(tile(summaryTiles([snapshot("phone", { devices: undefined, devicesPending: true })], NOW), "Devices")?.loading).toBe(true);
  });

  it("says how many keys it could not count", () => {
    const tiles = summaryTiles(
      [
        snapshot("phone", { status: status({ manga_count: 40 }) }),
        snapshot("family", { status: undefined, devices: undefined, devicesFailed: true }),
      ],
      NOW,
    );

    expect(tile(tiles, "Libraries")?.detail).toBe("across 1 key in use · 1 key not counted");
    expect(tile(tiles, "Last sync")?.detail).toBe('Pixel 9 on "phone" · 1 key not counted');
    expect(tile(tiles, "Devices")?.detail).toBe("1 up to date · 1 key not counted");
  });

  it("says the last sync is unknown when a key could not be counted and nothing else synced", () => {
    const tiles = summaryTiles(
      [snapshot("phone", { status: null }), snapshot("family", { status: undefined })],
      NOW,
    );

    expect(tile(tiles, "Last sync")).toMatchObject({ value: "Unknown", detail: "1 key not counted" });
  });

  it("says what is missing before anything is counted", () => {
    const tiles = summaryTiles([snapshot("phone", { status: null, devices: [] })], NOW);

    expect(tile(tiles, "Last sync")).toMatchObject({ value: "Not yet", detail: "No device has uploaded a library." });
    expect(tile(tiles, "Libraries")).toMatchObject({ value: "Not counted yet" });
    expect(tile(tiles, "Server backups")).toMatchObject({ value: "None yet" });
  });
});

describe("activityNote", () => {
  it("says the activity could not be loaded rather than that nothing synced", () => {
    expect(activityNote([snapshot("phone", { devices: undefined, devicesFailed: true })], 0)).toBe(
      "Could not load device activity.",
    );
    expect(activityNote([snapshot("phone"), snapshot("family", { devices: undefined, devicesFailed: true })], 1)).toBe(
      "Could not load device activity for 1 key.",
    );
  });

  it("says when no device has synced yet", () => {
    expect(activityNote([snapshot("phone", { devices: [] })], 0)).toBe("No device has synced yet.");
    expect(activityNote([snapshot("phone")], 1)).toBe("");
  });
});

describe("setupProgress", () => {
  it("counts the steps done and says how many are left", () => {
    expect(SETUP_STEPS).toBe(3);
    expect(setupProgress({ kind: "create-key" })).toEqual({
      done: 1,
      text: "1 of 3 done",
      description: "Two more steps and your library is the same on every device.",
    });
    expect(setupProgress({ kind: "connect-device", apiKey: apiKey("phone") })).toEqual({
      done: 2,
      text: "2 of 3 done",
      description: "One more step and your library is the same on every device.",
    });
  });
});
