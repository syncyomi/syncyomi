import { describe, expect, it } from "vitest";
import { connectBaseline, detectConnection } from "./connectModel";

const device = (extra: Partial<SyncDevice> = {}): SyncDevice => ({
  id: 1,
  device_id: "pixel-9",
  device_name: "Pixel 9",
  last_seen: "2026-12-06T12:00:00Z",
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_message: "",
  protocol: "v2",
  cursor: 4,
  created_at: "2026-12-06T12:00:00Z",
  ...extra,
});

const status = (extra: Partial<SyncStatus> = {}): SyncStatus => ({
  last_synced_at: "2026-12-06T12:00:00Z",
  last_event_at: "2026-12-06T12:00:00Z",
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_device: "Pixel 9",
  last_message: "",
  data_size: 0,
  data_updated_at: null,
  ...extra,
});

describe("detectConnection", () => {
  it("keeps waiting while only the devices that were there before show up", () => {
    const baseline = connectBaseline([device()], status());

    expect(detectConnection(baseline, [device()], status())).toEqual({ kind: "waiting" });
  });

  it("names a device that was not in the list when the dialog opened", () => {
    const baseline = connectBaseline([device()], status({ manga_count: 10 }));
    const kindle = device({ id: 7, device_id: "kindle", device_name: "Kindle", last_status: "running" });

    expect(detectConnection(baseline, [kindle, device()], status({ manga_count: 10 }))).toEqual({
      kind: "connected",
      device: "Kindle",
      mangaCount: 10,
    });
  });

  it("counts a forgotten device that comes back as new", () => {
    const baseline = connectBaseline([device({ id: 1 })], status());

    expect(detectConnection(baseline, [device({ id: 2 })], status()).kind).toBe("connected");
  });

  it("notices the first sync of a key that had none, even before the device is listed", () => {
    const baseline = connectBaseline([], null);

    expect(detectConnection(baseline, [], status({ last_device: "Pixel 9", manga_count: 0 }))).toEqual({
      kind: "connected",
      device: "Pixel 9",
      mangaCount: null,
    });
  });

  it("does not name a device the server does not know", () => {
    const baseline = connectBaseline([], null);

    expect(detectConnection(baseline, [], status({ last_device: "" }))).toEqual({
      kind: "connected",
      device: null,
      mangaCount: null,
    });
  });

  it("does not take a sync that only started as the first sync of the key", () => {
    const baseline = connectBaseline([], null);

    expect(detectConnection(baseline, [], status({ last_status: "running", last_synced_at: null }))).toEqual({
      kind: "waiting",
    });
  });

  it("explains a new device whose first sync failed", () => {
    const baseline = connectBaseline([], null);
    const kindle = device({ id: 3, device_name: "Kindle", last_status: "error", last_message: "request body too large" });

    const connection = detectConnection(baseline, [kindle], status({ last_status: "error" }));

    expect(connection).toMatchObject({ kind: "failed", device: "Kindle" });
    expect(connection.kind === "failed" && connection.explanation.kind).toBe("too-large");
  });

  it("explains a first sync that failed before the device was listed", () => {
    const baseline = connectBaseline([], null);

    const connection = detectConnection(
      baseline,
      [],
      status({ last_status: "error", last_synced_at: null, last_device: "Kindle", last_message: "body is not a valid backup" }),
    );

    expect(connection).toMatchObject({ kind: "failed", device: "Kindle" });
  });
});
