import { describe, expect, it } from "vitest";
import {
  bytesLabel,
  openSyncCount,
  progressPollInterval,
  progressPercent,
  progressSteps,
  progressValueText,
  secondsLeft,
  showsTimeLeft,
  syncAnnouncement,
  stageLine,
  startedLabel,
  syncTitle,
  syncWork,
  syncingTotal,
  timeLeftLabel,
  trackWork,
  type EstimateState,
} from "./syncProgressModel";

const MB = 1024 * 1024;
const NOW = Date.parse("2026-12-07T14:25:12Z");

const progress = (extra: Partial<SyncProgress> = {}): SyncProgress => ({
  device_id: "tab-s9",
  device_name: "Galaxy Tab S9",
  kind: "full",
  stage: "receiving",
  parts: null,
  upload: { received: 0, expected: 0 },
  bytes_received: 0,
  uploaded_items: 0,
  sent_items: 0,
  started_at: "2026-12-07T14:25:00Z",
  ...extra,
});

const status = (extra: Partial<SyncStatus> = {}): SyncStatus => ({
  last_synced_at: "2026-12-07T14:00:00Z",
  last_event_at: "2026-12-07T14:25:00Z",
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_device: "Galaxy Tab S9",
  last_message: "",
  data_size: 0,
  data_updated_at: null,
  ...extra,
});

const estimate = (
  first: [at: number, done: number],
  latest: [at: number, done: number],
  total: number,
  samples: number,
): EstimateState => ({
  series: "bytes",
  first: { at: first[0], done: first[1], total },
  latest: { at: latest[0], done: latest[1], total },
  samples,
});

describe("secondsLeft", () => {
  it.each([
    ["nothing seen yet", undefined, null],
    ["a single sample", estimate([0, 10], [0, 10], 100, 1), null],
    ["two samples under three seconds apart", estimate([0, 10], [2_999, 60], 100, 2), null],
    ["no progress since the first sample", estimate([0, 10], [5_000, 10], 100, 4), null],
    ["a total that is not known", estimate([0, 10], [5_000, 20], 0, 4), null],
    ["a steady upload", estimate([0, 20 * MB], [4_000, 30 * MB], 70 * MB, 5), 16],
    ["exactly three seconds and two samples", estimate([0, 0], [3_000, 30], 100, 2), 7],
    ["a fraction of a second left", estimate([0, 0], [4_000, 99], 100, 3), 1],
    ["nothing left", estimate([0, 0], [4_000, 100], 100, 3), null],
    ["more received than expected", estimate([0, 0], [4_000, 120], 100, 3), null],
    ["a crawl that would take days", estimate([0, 0], [10_000, 1], 10_000_000, 9), 3_600],
  ])("%s", (_name, state, expected) => {
    expect(secondsLeft(state)).toBe(expected);
  });

  it("is never negative", () => {
    for (const done of [0, 1, 50, 99, 100, 101, 5_000]) {
      const left = secondsLeft(estimate([0, 0], [6_000, done], 100, 5));
      expect(left === null || left > 0).toBe(true);
    }
  });
});

describe("timeLeftLabel", () => {
  it.each([
    [1, "about 1 second left"],
    [7, "about 7 seconds left"],
    [18, "about 20 seconds left"],
    [22, "about 20 seconds left"],
    [56, "about 55 seconds left"],
    [58, "about 1 minute left"],
    [89, "about 1 minute left"],
    [95, "about 2 minutes left"],
    [3_600, "about 60 minutes left"],
  ])("%d seconds reads %j", (seconds, label) => {
    expect(timeLeftLabel(seconds)).toBe(label);
  });
});

describe("trackWork", () => {
  const work = { series: "bytes:100", done: 10, total: 100 };

  it("starts with one sample", () => {
    expect(trackWork(undefined, work, 1_000)).toEqual({
      series: "bytes:100",
      first: { at: 1_000, done: 10, total: 100 },
      latest: { at: 1_000, done: 10, total: 100 },
      samples: 1,
    });
  });

  it("keeps the first sample as the upload moves on", () => {
    const next = trackWork(trackWork(undefined, work, 1_000), { ...work, done: 40 }, 2_000);

    expect(next.first).toEqual({ at: 1_000, done: 10, total: 100 });
    expect(next.latest).toEqual({ at: 2_000, done: 40, total: 100 });
    expect(next.samples).toBe(2);
  });

  it("starts again for another upload or when the count goes back", () => {
    const first = trackWork(trackWork(undefined, work, 1_000), { ...work, done: 40 }, 2_000);

    expect(trackWork(first, { series: "bytes:300", done: 5, total: 300 }, 3_000).samples).toBe(1);
    expect(trackWork(first, { ...work, done: 20 }, 3_000).samples).toBe(1);
  });
});

describe("syncWork", () => {
  it("measures an upload without parts in bytes", () => {
    expect(syncWork(progress({ upload: { received: 26 * MB, expected: 70 * MB } }))).toEqual({
      series: `bytes:${70 * MB}`,
      done: 26 * MB,
      total: 70 * MB,
    });
  });

  it("measures a sync in parts in parts, counting the part in flight by its bytes", () => {
    const sync = progress({ parts: { done: 2, total: 8 }, upload: { received: 5 * MB, expected: 10 * MB } });

    expect(syncWork(sync)).toEqual({ series: "parts:8", done: 2.5, total: 8 });
  });

  it("counts only finished parts when the part in flight has no known length", () => {
    const sync = progress({ parts: { done: 2, total: 8 }, upload: { received: 5 * MB, expected: 0 } });

    expect(syncWork(sync)).toEqual({ series: "parts:8", done: 2, total: 8 });
  });

  it("never counts past the last part", () => {
    const sync = progress({ parts: { done: 8, total: 8 }, upload: { received: 5, expected: 5 } });

    expect(syncWork(sync)?.done).toBe(8);
  });

  it("has nothing to measure without parts or a known length", () => {
    expect(syncWork(progress({ upload: { received: 5 * MB, expected: 0 } }))).toBeNull();
  });
});

describe("the progress bar", () => {
  it.each([
    ["bytes", progress({ upload: { received: 26 * MB, expected: 70 * MB } }), 37, "37%"],
    ["parts", progress({ parts: { done: 2, total: 8 } }), 25, "part 3 of 8"],
    ["the last part", progress({ parts: { done: 8, total: 8 } }), 100, "part 8 of 8"],
    ["more than expected", progress({ upload: { received: 80, expected: 70 } }), 100, "100%"],
    ["a single part", progress({ parts: { done: 0, total: 1 }, upload: { received: 35, expected: 70 } }), 50, "50%"],
  ])("shows %s", (_name, sync, percent, text) => {
    expect(progressPercent(sync)).toBe(percent);
    expect(progressValueText(sync)).toBe(text);
  });

  it("has no value when nothing can be measured", () => {
    expect(progressPercent(progress())).toBeNull();
  });
});

describe("stageLine", () => {
  it.each([
    [progress({ stage: "receiving" }), "Receiving its library"],
    [progress({ stage: "merging" }), "Merging with the library"],
    [progress({ stage: "sending" }), "Sending back what it lacks"],
    [progress({ stage: "receiving", parts: { done: 2, total: 8 } }), "Receiving its library · part 3 of 8"],
    [progress({ stage: "sending", parts: { done: 7, total: 8 } }), "Sending back what it lacks · part 8 of 8"],
    [progress({ stage: "receiving", parts: { done: 0, total: 1 } }), "Receiving its library"],
    [progress({ stage: "sending", parts: { done: 0, total: 1 } }), "Sending back what it lacks"],
    [progress({ stage: "waiting" }), "Getting ready"],
    [progress({ stage: "waiting", parts: { done: 2, total: 8 } }), "Waiting for the next part · part 3 of 8"],
    [progress({ stage: "waiting", parts: { done: 8, total: 8 } }), "Finishing up"],
    [progress({ stage: "waiting", bytes_received: 10 }), "Finishing up"],
  ])("%#", (sync, line) => {
    expect(stageLine(sync)).toBe(line);
  });
});

describe("bytesLabel", () => {
  it.each([
    [{ received: 26 * MB, expected: 70 * MB }, "26 of 70 MB"],
    [{ received: 2.14 * MB, expected: 9.4 * MB }, "2.1 of 9.4 MB"],
    [{ received: 0, expected: 512 * 1024 }, "0 of 512 KB"],
    [{ received: 0, expected: 9.4 * MB }, "0 of 9.4 MB"],
    [{ received: 300, expected: 900 }, "300 of 900 B"],
    [{ received: 1.5 * 1024 * MB, expected: 2 * 1024 * MB }, "1.5 of 2.0 GB"],
  ])("%j reads %j", (bytes, label) => {
    expect(bytesLabel(progress({ upload: bytes }))).toBe(label);
  });

  it("is absent when the length is not known", () => {
    expect(bytesLabel(progress({ upload: { received: 26 * MB, expected: 0 } }))).toBeNull();
  });
});

describe("progressSteps", () => {
  const states = (sync: SyncProgress) => progressSteps(sync).map((step) => step.state);
  const labels = (sync: SyncProgress) => progressSteps(sync).map((step) => step.label);

  it("names the first step for what is happening and the others plainly", () => {
    expect(labels(progress({ stage: "receiving" }))).toEqual([
      "Receiving from device",
      "Merging with the library",
      "Sending back what it lacks",
    ]);
    expect(labels(progress({ stage: "merging" }))[0]).toBe("Received from device");
    expect(labels(progress({ stage: "waiting" }))[0]).toBe("Receiving from device");
    expect(labels(progress({ stage: "waiting", bytes_received: 10 }))[0]).toBe("Received from device");
  });

  it.each([
    [progress({ stage: "receiving" }), ["current", "upcoming", "upcoming"]],
    [progress({ stage: "merging" }), ["done", "current", "upcoming"]],
    [progress({ stage: "sending" }), ["done", "done", "current"]],
    [progress({ stage: "waiting" }), ["upcoming", "upcoming", "upcoming"]],
    [progress({ stage: "waiting", parts: { done: 2, total: 8 } }), ["current", "upcoming", "upcoming"]],
    [progress({ stage: "waiting", parts: { done: 8, total: 8 } }), ["done", "done", "done"]],
    [progress({ stage: "waiting", bytes_received: 10 }), ["done", "done", "done"]],
  ])("%#", (sync, expected) => {
    expect(states(sync)).toEqual(expected);
  });
});

describe("what is said", () => {
  it("titles the panel with the device", () => {
    expect(syncTitle(progress())).toBe("Galaxy Tab S9 is syncing");
    expect(syncTitle(progress({ device_name: "" }))).toBe("A device is syncing");
  });

  it("says when the sync started", () => {
    expect(startedLabel("2026-12-07T14:25:00Z", NOW)).toBe("Started 12 seconds ago");
    expect(startedLabel("2026-12-07T14:22:00Z", NOW)).toBe("Started 3 minutes ago");
    expect(startedLabel("2026-12-07T14:25:12Z", NOW)).toBe("Started just now");
    expect(startedLabel("2026-12-07T14:25:30Z", NOW)).toBe("Started just now");
  });

  it("announces a device when it starts and when it finishes, and nothing in between", () => {
    const tablet = progress();
    const merging = progress({ stage: "merging", upload: { received: 5, expected: 9 } });

    expect(syncAnnouncement([], [tablet])).toBe("Galaxy Tab S9 started syncing");
    expect(syncAnnouncement([tablet], [merging])).toBeNull();
    expect(syncAnnouncement([merging], [])).toBe("Galaxy Tab S9 finished syncing");
    expect(syncAnnouncement([], [])).toBeNull();
  });

  it("gives each of two devices its own announcement", () => {
    const tablet = progress();
    const phone = progress({ device_id: "phone", device_name: "Pixel" });

    expect(syncAnnouncement([tablet], [tablet, phone])).toBe("Pixel started syncing");
    expect(syncAnnouncement([tablet, phone], [phone])).toBe("Galaxy Tab S9 finished syncing");
    expect(syncAnnouncement([], [tablet, phone])).toBe("Galaxy Tab S9 started syncing. Pixel started syncing");
    expect(syncAnnouncement([tablet], [phone])).toBe("Galaxy Tab S9 finished syncing. Pixel started syncing");
  });

  it("names a device that reported no name", () => {
    expect(syncAnnouncement([], [progress({ device_name: "" })])).toBe("A device started syncing");
  });
});

describe("showsTimeLeft", () => {
  it.each([
    [progress({ stage: "receiving", upload: { received: 1, expected: 9 } }), true],
    [progress({ stage: "merging", upload: { received: 9, expected: 9 } }), false],
    [progress({ stage: "merging", parts: { done: 2, total: 8 } }), true],
    [progress({ stage: "waiting", parts: { done: 8, total: 8 } }), false],
  ])("%#", (sync, expected) => {
    expect(showsTimeLeft(sync)).toBe(expected);
  });
});

describe("progressPollInterval", () => {
  it.each([
    ["no sync listed", 0, false, 5_000],
    ["a sync listed", 1, false, 1_000],
    ["a failed request", 1, true, 5_000],
  ])("%s", (_name, listed, failed, expected) => {
    expect(progressPollInterval(listed, failed)).toBe(expected);
  });
});

describe("syncingTotal", () => {
  it("adds up the syncs of every key", () => {
    const statuses = [
      status({ syncing: 2 }),
      status({ last_status: "running" }),
      status({ last_status: "running", syncing: 1 }),
      status(),
      null,
      undefined,
    ];

    expect(syncingTotal(statuses, NOW)).toBe(4);
  });

  it("ignores a sync that stalled", () => {
    const stalled = status({ last_status: "running", last_event_at: "2026-12-07T13:00:00Z" });

    expect(syncingTotal([stalled], NOW)).toBe(0);
    expect(openSyncCount(stalled, NOW)).toBe(0);
  });
});
