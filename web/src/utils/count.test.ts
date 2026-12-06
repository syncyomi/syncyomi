import { describe, expect, it } from "vitest";
import { countOf, formatCount } from "./count";

describe("countOf", () => {
  it("uses the singular for one", () => {
    expect(countOf(1, "device", "devices")).toBe("1 device");
  });

  it("uses the plural and groups thousands otherwise", () => {
    expect(countOf(0, "device", "devices")).toBe("0 devices");
    expect(countOf(1200, "device", "devices")).toBe("1,200 devices");
  });

  it("groups thousands in a bare number", () => {
    expect(formatCount(9140)).toBe("9,140");
  });
});
