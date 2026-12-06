import { describe, expect, it } from "vitest";
import { availableRelease, checksForUpdates } from "./updates";

const githubRelease = (extra: Record<string, unknown> = {}) => ({
  tag_name: "v1.9.0",
  name: "v1.9.0",
  html_url: "https://github.com/SyncYomi/SyncYomi/releases/tag/v1.9.0",
  published_at: "2026-12-06T10:00:00Z",
  ...extra,
});

describe("checksForUpdates", () => {
  it("checks a release build", () => {
    expect(checksForUpdates("1.8.1")).toBe(true);
  });

  it.each(["dev", "develop", "master", "latest", "", undefined])(
    "does not check the %j build the server never checks",
    (version) => {
      expect(checksForUpdates(version)).toBe(false);
    },
  );
});

describe("availableRelease", () => {
  it("returns the release the server reports as newer", () => {
    expect(availableRelease(githubRelease(), "1.8.1")?.tag_name).toBe("v1.9.0");
  });

  it("returns null on a development build even when a release is cached", () => {
    expect(availableRelease(githubRelease(), "dev")).toBeNull();
  });

  it("returns null until the server version is known", () => {
    expect(availableRelease(githubRelease(), undefined)).toBeNull();
  });

  it.each([
    ["no content", new Response(null, { status: 204 })],
    ["nothing", undefined],
    ["null", null],
    ["a release without a tag", githubRelease({ tag_name: "" })],
    ["a tag that is not text", githubRelease({ tag_name: 190 })],
  ])("returns null for %s", (_label, data) => {
    expect(availableRelease(data, "1.8.1")).toBeNull();
  });
});
