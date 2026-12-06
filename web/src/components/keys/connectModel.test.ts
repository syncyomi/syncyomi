import { describe, expect, it } from "vitest";
import { connectAddress, detectConnection } from "./connectModel";

const device = (extra: Partial<SyncDevice> = {}): SyncDevice => ({
  id: 1,
  device_id: "pixel-9",
  device_name: "Pixel 9",
  display_name: "",
  app_name: "",
  app_version: "",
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
    const baseline = { deviceIds: new Set([1]), hadStatus: true };

    expect(detectConnection(baseline, [device()], status())).toEqual({ kind: "waiting" });
  });

  it("names a device that was not in the list when the dialog opened", () => {
    const baseline = { deviceIds: new Set([1]), hadStatus: true };
    const kindle = device({ id: 7, device_id: "kindle", device_name: "Kindle", last_status: "running" });

    expect(detectConnection(baseline, [kindle, device()], status({ manga_count: 10 }))).toEqual({
      kind: "connected",
      device: "Kindle",
      mangaCount: 10,
    });
  });

  it("counts a forgotten device that comes back as new", () => {
    const baseline = { deviceIds: new Set([1]), hadStatus: true };

    expect(detectConnection(baseline, [device({ id: 2 })], status()).kind).toBe("connected");
  });

  it("notices the first sync of a key that had none, even before the device is listed", () => {
    const baseline = { deviceIds: new Set<number>(), hadStatus: false };

    expect(detectConnection(baseline, [], status({ last_device: "Pixel 9", manga_count: 0 }))).toEqual({
      kind: "connected",
      device: "Pixel 9",
      mangaCount: null,
    });
  });

  it("does not name a device the server does not know", () => {
    const baseline = { deviceIds: new Set<number>(), hadStatus: false };

    expect(detectConnection(baseline, [], status({ last_device: "" }))).toEqual({
      kind: "connected",
      device: null,
      mangaCount: null,
    });
  });

  it("does not take a sync that only started as the first sync of the key", () => {
    const baseline = { deviceIds: new Set<number>(), hadStatus: false };

    expect(detectConnection(baseline, [], status({ last_status: "running", last_synced_at: null }))).toEqual({
      kind: "waiting",
    });
  });

  it("explains a new device whose first sync failed", () => {
    const baseline = { deviceIds: new Set<number>(), hadStatus: false };
    const kindle = device({ id: 3, device_name: "Kindle", last_status: "error", last_message: "The upload is larger than the server's limit. Raise syncMaxBodySizeMB on the server." });

    const connection = detectConnection(baseline, [kindle], status({ last_status: "error" }));

    expect(connection).toMatchObject({ kind: "failed", device: "Kindle" });
    expect(connection.kind === "failed" && connection.explanation.kind).toBe("too-large");
  });

  it("explains a first sync that failed before the device was listed", () => {
    const baseline = { deviceIds: new Set<number>(), hadStatus: false };

    const connection = detectConnection(
      baseline,
      [],
      status({ last_status: "error", last_synced_at: null, last_device: "Kindle", last_message: "body is not a valid backup" }),
    );

    expect(connection).toMatchObject({ kind: "failed", device: "Kindle" });
  });

  it("calls a device by the name it was given", () => {
    const baseline = { deviceIds: new Set<number>(), hadStatus: false };

    expect(detectConnection(baseline, [device({ display_name: "Kitchen tablet" })], status())).toMatchObject({
      kind: "connected",
      device: "Kitchen tablet",
    });
  });

  it("maps the name in a first sync's status to the name the listed device was given", () => {
    const baseline = { deviceIds: new Set([1]), hadStatus: false };
    const renamed = [device({ display_name: "Kitchen tablet" })];

    expect(detectConnection(baseline, renamed, status())).toMatchObject({ kind: "connected", device: "Kitchen tablet" });
    expect(
      detectConnection(baseline, renamed, status({ last_status: "error", last_synced_at: null, last_message: "boom" })),
    ).toMatchObject({ kind: "failed", device: "Kitchen tablet" });
  });

  it("ignores new-looking devices until a device list has loaded once", () => {
    const baseline = { deviceIds: null, hadStatus: true };

    expect(detectConnection(baseline, [device({ id: 5 })], status())).toEqual({ kind: "waiting" });
  });

  it("still notices a first sync when the device list has not loaded", () => {
    const baseline = { deviceIds: null, hadStatus: false };

    expect(detectConnection(baseline, [device({ id: 5 })], status({ last_device: "Kindle" })).kind).toBe("connected");
  });

  it("does not take a synced status as new while it is unknown whether the key had one", () => {
    const baseline = { deviceIds: new Set([1]), hadStatus: null };

    expect(detectConnection(baseline, [device()], status())).toEqual({ kind: "waiting" });
  });
});

describe("connectAddress", () => {
  const LOOPBACK_ORIGINS = [
    "http://localhost:8282",
    "http://app.localhost:8282",
    "http://127.0.0.1:8282",
    "http://127.4.5.6:8282",
    "http://[::1]:8282",
    "http://[::ffff:127.0.0.1]:8282",
    "http://0.0.0.0:8282",
    "http://localhost.:8282",
    "http://foo.localhost.:8282",
  ];

  it.each(LOOPBACK_ORIGINS)("offers the detected network address in place of %s", (origin) => {
    expect(connectAddress(origin, "/", ["192.168.0.14"])).toEqual({
      kind: "network",
      addresses: ["http://192.168.0.14:8282"],
    });
  });

  it.each([
    ["http://localhost:8282", "/syncyomi/", "http://10.0.0.5:8282/syncyomi"],
    ["https://localhost:8443", "/", "https://10.0.0.5:8443"],
    ["https://127.0.0.1", "/sync/", "https://10.0.0.5/sync"],
    ["http://localhost", "/", "http://10.0.0.5"],
  ])("keeps the scheme, port and base path of %s with base %s", (origin, base, address) => {
    expect(connectAddress(origin, base, ["10.0.0.5"])).toEqual({ kind: "network", addresses: [address] });
  });

  it("offers every detected address in the order the server gave them", () => {
    expect(connectAddress("http://localhost:8282", "/", ["192.168.0.14", "10.0.0.5", "100.101.102.103"])).toEqual({
      kind: "network",
      addresses: ["http://192.168.0.14:8282", "http://10.0.0.5:8282", "http://100.101.102.103:8282"],
    });
  });

  it.each(LOOPBACK_ORIGINS)("does not offer %s and has no address to suggest when none was detected", (origin) => {
    expect(connectAddress(origin, "/", [])).toEqual({ kind: "this-computer" });
  });

  it.each([
    ["http://192.168.1.20:8282", "/", "http://192.168.1.20:8282"],
    ["http://[fd00::20]:8282", "/", "http://[fd00::20]:8282"],
    ["https://sync.example.com", "/", "https://sync.example.com"],
    ["https://example.com", "/syncyomi/", "https://example.com/syncyomi"],
  ])("offers %s with base %s as %s, whatever the server detected", (origin, base, address) => {
    expect(connectAddress(origin, base, ["10.0.0.5"])).toEqual({ kind: "reachable", address });
  });
  it("takes a device created after the dialog opened as new even when it is in the starting list", () => {
    const openedAt = Date.parse("2026-12-06T12:00:00Z");
    const late = device({ id: 7, device_name: "Kindle", created_at: "2026-12-06T12:00:30Z" });
    const baseline = { deviceIds: new Set([1, 7]), hadStatus: true, openedAt };

    expect(detectConnection(baseline, [late, device()], status())).toMatchObject({ kind: "connected", device: "Kindle" });
  });

  it("keeps waiting for devices created before the dialog opened", () => {
    const openedAt = Date.parse("2026-12-06T13:00:00Z");
    const baseline = { deviceIds: new Set([1]), hadStatus: true, openedAt };

    expect(detectConnection(baseline, [device()], status())).toEqual({ kind: "waiting" });
  });

});
