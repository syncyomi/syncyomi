import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import type { Notification } from "@/types/Notification";
import { mountWithProviders } from "@/test/mountWithProviders";

const { notifications } = vi.hoisted(() => ({
  notifications: { getAll: vi.fn(), create: vi.fn(), update: vi.fn(), delete: vi.fn(), test: vi.fn() },
}));

vi.mock("@/api/APIClient", () => ({ APIClient: { notifications } }));

import NotificationsView from "./NotificationsView.vue";

const destination: Notification = {
  id: 1,
  name: "Sync alerts",
  enabled: true,
  type: "DISCORD",
  events: ["SYNC_FAILED"],
  webhook: "https://discord.com/api/webhooks/1/token",
  token: "",
  api_key: "",
  channel: "",
};

const buttonNames = (): string[] =>
  [...document.querySelectorAll("button")].map((button) => button.textContent?.trim() ?? "");

describe("NotificationsView", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(notifications).forEach((mock) => mock.mockReset());
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it.each([
    ["no notifications", []],
    ["notifications", [destination]],
  ])("adds only through the type picker with %s", async (_state, list) => {
    notifications.getAll.mockResolvedValue(list);

    mountWithProviders(NotificationsView);
    await flushPromises();

    expect(buttonNames()).not.toContain("Add notification");
    expect(document.querySelectorAll("[data-type-option]")).toHaveLength(5);
  });
});
