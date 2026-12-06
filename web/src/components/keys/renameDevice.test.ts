import { describe, expect, it } from "vitest";
import { ApiError } from "@/api/ApiError";
import { renameError, renameStep } from "./renameDevice";

const device = (extra: Partial<SyncDevice> = {}): SyncDevice => ({
  id: 1,
  device_id: "tab-s9",
  device_name: "Galaxy Tab S9",
  display_name: "",
  app_name: "",
  app_version: "",
  last_seen: "2026-12-06T11:00:00Z",
  last_event: "",
  last_status: "",
  last_message: "",
  protocol: "v2",
  cursor: 0,
  created_at: "2026-12-06T10:00:00Z",
  ...extra,
});

describe("renameStep", () => {
  it.each([
    ["a new name", device(), "  Kitchen tablet ", { kind: "save", name: "Kitchen tablet" }],
    ["the shown name", device(), "Galaxy Tab S9", { kind: "unchanged" }],
    ["the shown name with spaces", device({ display_name: "Kitchen" }), "  Kitchen  ", { kind: "unchanged" }],
    ["nothing for a renamed device", device({ display_name: "Kitchen" }), "   ", { kind: "save", name: "" }],
    [
      "the reported name for a renamed device",
      device({ display_name: "Kitchen" }),
      "Galaxy Tab S9",
      { kind: "save", name: "Galaxy Tab S9" },
    ],
    ["nothing for a device that was never renamed", device(), "  ", { kind: "invalid", message: "Enter a name" }],
    ["a tab", device(), "Kitchen\ttablet", { kind: "invalid", message: "Remove special characters." }],
    ["65 characters", device(), "x".repeat(65), { kind: "invalid", message: "Use 64 characters or fewer." }],
    ["64 emoji", device(), "🙂".repeat(64), { kind: "save", name: "🙂".repeat(64) }],
  ] as const)("decides what to do with %s", (_case, target, input, step) => {
    expect(renameStep(target, input)).toEqual(step);
  });
});

describe("renameError", () => {
  it("shows the server's reason for a rejected name as a sentence", () => {
    const rejected = new ApiError('{"message":"name must be at most 64 characters without control characters"}\n', 400);

    expect(renameError(rejected)).toBe("Name must be at most 64 characters without control characters.");
  });

  it("shows a plain-text reason too", () => {
    expect(renameError(new ApiError("Invalid request body\n", 400))).toBe("Invalid request body.");
  });

  it.each([
    ["a missing device", new ApiError("", 404)],
    ["a server error", new ApiError('{"message":"database is locked"}', 500)],
    ["an empty rejection", new ApiError("", 400)],
    ["an HTML page", new ApiError("<html><body>Bad Request</body></html>", 400)],
    ["a network failure", new TypeError("Failed to fetch")],
  ])("says to try again after %s", (_case, error) => {
    expect(renameError(error)).toBe("Could not rename the device. Try again.");
  });
});
