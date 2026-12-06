import { describe, expect, it } from "vitest";
import { compareAppVersions, updateHint } from "./deviceUpdateHint";

const device = (extra: Partial<SyncDevice> = {}): SyncDevice => ({
  id: 1,
  device_id: "tab-s9",
  device_name: "Galaxy Tab S9",
  display_name: "",
  app_name: "TachiyomiSY",
  app_version: "1.12.0",
  last_seen: "2026-12-06T11:00:00Z",
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_message: "",
  protocol: "v2",
  cursor: 12,
  created_at: "2026-12-01T11:00:00Z",
  ...extra,
});

describe("compareAppVersions", () => {
  it.each([
    ["1.12.0", "1.12.1", -1],
    ["1.12.1", "1.12.0", 1],
    ["1.9", "1.10", -1],
    ["v1.2", "1.2.0", 0],
    ["V2.0", "2", 0],
    ["1.2.0-beta.3", "1.2.0", 0],
    ["1.2.0+r5", "1.2.1", -1],
    [" 1.4.0 ", "1.4.0", 0],
  ] as const)("compares %s with %s as %i", (a, b, expected) => {
    expect(compareAppVersions(a, b)).toBe(expected);
  });

  it.each([
    ["preview", "1.0"],
    ["1.0", "preview"],
    ["", "1.0"],
    ["1..2", "1.2"],
    ["1.2.", "1.2"],
    ["v", "1.0"],
    ["1.2a", "1.2"],
  ])("cannot compare %j with %j", (a, b) => {
    expect(compareAppVersions(a, b)).toBeNull();
  });
});

describe("updateHint", () => {
  it("asks a device on the older sync method to update", () => {
    const old = device({ id: 2, protocol: "v1", app_name: "", app_version: "" });

    expect(updateHint(old, [device(), old])).toBe(
      "Uses the older, slower sync. Update the app.",
    );
  });

  it("asks a lone device on the older sync method to update, since this server supports the newer one", () => {
    const old = device({ protocol: "v1" });

    expect(updateHint(old, [old])).toBe(
      "Uses the older, slower sync. Update the app.",
    );
  });

  it("names the newer version another device on the key runs", () => {
    const behind = device({ id: 2, app_version: "1.12.0" });
    const ahead = device({ id: 3, app_version: "1.12.1" });

    expect(updateHint(behind, [ahead, behind])).toBe(
      "TachiyomiSY 1.12.1 is on another device. This one has 1.12.0.",
    );
  });

  it("names the newest version when several devices are ahead", () => {
    const behind = device({ id: 2, app_version: "1.9" });
    const others = [device({ id: 3, app_version: "1.10" }), device({ id: 4, app_version: "1.11.2" })];

    expect(updateHint(behind, [...others, behind])).toBe(
      "TachiyomiSY 1.11.2 is on another device. This one has 1.9.",
    );
  });

  it("matches the app name without regard to case", () => {
    const behind = device({ id: 2, app_name: "tachiyomisy", app_version: "1.0.0" });

    expect(updateHint(behind, [device(), behind])).toBe(
      "TachiyomiSY 1.12.0 is on another device. This one has 1.0.0.",
    );
  });

  it.each([
    ["the same version", { app_version: "1.12.0" }],
    ["the same version written differently", { app_version: "v1.12" }],
    ["a newer version", { app_version: "1.13.0" }],
    ["a version that does not parse", { app_version: "preview" }],
    ["no version", { app_version: "" }],
    ["a different app", { app_name: "Mihon", app_version: "0.1.0" }],
  ])("gives no hint to a device that runs %s", (_case, extra: Partial<SyncDevice>) => {
    const candidate = device({ id: 2, ...extra });

    expect(updateHint(candidate, [device({ app_version: "1.12.0" }), candidate])).toBeNull();
  });

  it("gives no hint when the newer device runs a version that does not parse", () => {
    const candidate = device({ id: 2, app_version: "1.0.0" });

    expect(updateHint(candidate, [device({ app_version: "nightly" }), candidate])).toBeNull();
  });

  it("gives no hint when neither device reports an app", () => {
    const candidate = device({ id: 2, app_name: "", app_version: "1.0.0" });

    expect(updateHint(candidate, [device({ app_name: "", app_version: "2.0.0" }), candidate])).toBeNull();
  });

  it("gives no hint to a device that has never synced", () => {
    const fresh = device({ id: 2, protocol: "", app_version: "1.0.0" });

    expect(updateHint(fresh, [device(), fresh])).toBeNull();
  });
});
