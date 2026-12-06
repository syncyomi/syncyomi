import { describe, expect, it } from "vitest";
import { displayVersion, isDevelopmentVersion, normalizeVersion, releasePageUrl, sameVersion } from "./version";

describe("isDevelopmentVersion", () => {
  it.each(["dev", "develop", "master", "latest", ""])(
    "treats %j as a build the server never checks for updates",
    (version) => {
      expect(isDevelopmentVersion(version)).toBe(true);
    },
  );

  it.each(["1.8.1", "v1.8.1", "1.9.0-beta.1", "Dev", "nightly"])("treats %j as a release", (version) => {
    expect(isDevelopmentVersion(version)).toBe(false);
  });
});

describe("displayVersion", () => {
  it("prefixes a release number with v", () => {
    expect(displayVersion("1.8.1")).toBe("v1.8.1");
  });

  it("shows a branch build by its name", () => {
    expect(displayVersion("develop")).toBe("develop");
  });
});

describe("releasePageUrl", () => {
  it("keeps an https link to github.com", () => {
    const url = "https://github.com/SyncYomi/SyncYomi/releases/tag/v1.9.0";

    expect(releasePageUrl(url)).toBe(url);
  });

  it.each([
    ["a script link", "javascript:alert(1)"],
    ["plain http", "http://github.com/SyncYomi/SyncYomi/releases/tag/v1.9.0"],
    ["another host", "https://example.com/releases/tag/v1.9.0"],
    ["a look-alike host", "https://github.com.example.com/releases"],
    ["a subdomain", "https://evil.github.com/releases"],
    ["credentials before the host", "https://github.com@example.com/releases"],
    ["a relative path", "/releases/tag/v1.9.0"],
    ["an empty string", ""],
  ])("gives no link for %s", (_case, url) => {
    expect(releasePageUrl(url)).toBeNull();
  });
});

describe("normalizeVersion", () => {
  it.each([
    ["1.8.1", "1.8.1"],
    ["v1.8.1", "1.8.1"],
    [" V1.8.1 ", "1.8.1"],
  ])("reads %j as %j", (version, expected) => {
    expect(normalizeVersion(version)).toBe(expected);
  });
});

describe("sameVersion", () => {
  it("matches a version with or without a leading v", () => {
    expect(sameVersion("v1.8.1", "1.8.1")).toBe(true);
  });

  it("tells different versions apart", () => {
    expect(sameVersion("1.8.0", "1.8.1")).toBe(false);
  });
});
