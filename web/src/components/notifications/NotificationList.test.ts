import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { ApiError } from "@/api/ApiError";
import type { Notification } from "@/types/Notification";
import { bodyText, dialog, findButton, mountWithToaster } from "@/components/common/testHarness";

const { notifications } = vi.hoisted(() => ({
  notifications: {
    getAll: vi.fn(),
    create: vi.fn(),
    update: vi.fn(),
    delete: vi.fn(),
    test: vi.fn(),
  },
}));

vi.mock("@/api/APIClient", () => ({ APIClient: { notifications } }));

import NotificationList from "./NotificationList.vue";

const SECRET = "https://discord.com/api/webhooks/1/very-secret-token";

const destination = (extra: Partial<Notification> = {}): Notification => ({
  id: 1,
  name: "Sync alerts",
  enabled: true,
  type: "DISCORD",
  events: ["SYNC_FAILED", "SYNC_ERROR"],
  webhook: SECRET,
  token: "",
  api_key: "",
  channel: "",
  ...extra,
});

const mountList = async () => {
  const mounted = mountWithToaster(NotificationList);
  await flushPromises();
  return mounted;
};

const cardFor = (name: string): HTMLElement => {
  const title = [...document.querySelectorAll("h2")].find((h) => h.textContent?.trim() === name);
  const card = title?.closest("section");
  if (!card) throw new Error(`No card for ${name}`);
  return card;
};

const toggleFor = (name: string): HTMLElement => {
  const toggle = cardFor(name).querySelector<HTMLElement>("[role='switch']");
  if (!toggle) throw new Error(`No switch for ${name}`);
  return toggle;
};

describe("NotificationList", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(notifications).forEach((mock) => mock.mockReset());
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows placeholders while loading", async () => {
    notifications.getAll.mockReturnValue(new Promise(() => {}));

    await mountList();

    expect(document.querySelector("[aria-busy='true'] [data-slot='skeleton']")).not.toBeNull();
  });

  it("explains notifications and offers every supported type when there are none", async () => {
    notifications.getAll.mockResolvedValue([]);

    await mountList();

    expect(bodyText()).toContain("Notifications send a message");
    const types = [...document.querySelectorAll("[data-type-option]")].map(
      (option) => option.querySelector("[data-type-label]")?.textContent?.trim(),
    );
    expect(types).toEqual(["Discord", "Telegram", "ntfy", "Webhook", "Notifiarr"]);
  });

  it("shows each destination with its type, state and events", async () => {
    notifications.getAll.mockResolvedValue([
      destination(),
      destination({ id: 2, name: "Phone push", type: "NTFY", enabled: false, events: [] }),
    ]);

    await mountList();

    expect(cardFor("Sync alerts").textContent).toContain("Discord");
    expect(cardFor("Sync alerts").textContent).toContain("a sync fails");
    expect(cardFor("Sync alerts").textContent).toContain("a sync has an error");
    expect(cardFor("Phone push").textContent).toContain("ntfy · turned off");
    expect(cardFor("Phone push").textContent).toContain("No events chosen yet");
    expect(bodyText()).toContain("Add another");
  });

  it("turns a destination off at once and back on when saving fails", async () => {
    notifications.getAll.mockResolvedValue([destination()]);
    let reject: (error: Error) => void = () => {};
    notifications.update.mockReturnValue(
      new Promise((_resolve, fail) => {
        reject = fail;
      }),
    );
    await mountList();

    toggleFor("Sync alerts").click();
    await flushPromises();
    expect(toggleFor("Sync alerts").getAttribute("aria-checked")).toBe("false");
    expect(notifications.update).toHaveBeenCalledWith(
      expect.objectContaining({ id: 1, enabled: false, webhook: SECRET }),
    );

    reject(new Error("offline"));
    await flushPromises();

    await vi.waitFor(() =>
      expect(toggleFor("Sync alerts").getAttribute("aria-checked")).toBe("true"),
    );
    await vi.waitFor(() =>
      expect(bodyText()).toContain("Could not turn Sync alerts off. Try again."),
    );
  });

  it("sends a test to a saved destination", async () => {
    notifications.getAll.mockResolvedValue([destination()]);
    notifications.test.mockResolvedValue(undefined);
    await mountList();

    findButton("Send a test to Sync alerts").click();
    await flushPromises();

    expect(notifications.test).toHaveBeenCalledWith(expect.objectContaining({ id: 1, webhook: SECRET }));
    await vi.waitFor(() => expect(bodyText()).toContain("Test messages sent to Sync alerts"));
  });

  it("reports a failed test without the destination's address", async () => {
    notifications.getAll.mockResolvedValue([destination()]);
    notifications.test.mockRejectedValue(
      new ApiError(JSON.stringify({ message: `bad status: 404 body: ${SECRET}` }), 500),
    );
    await mountList();

    findButton("Send a test to Sync alerts").click();
    await flushPromises();

    await vi.waitFor(() => expect(bodyText()).toContain("The destination answered with HTTP 404."));
    expect(bodyText()).not.toContain("very-secret-token");
  });

  it("opens the form for the picked type", async () => {
    notifications.getAll.mockResolvedValue([]);
    await mountList();

    findButton(/^Discord/).click();
    await flushPromises();

    expect(dialog().textContent).toContain("Webhook URL");
    expect(dialog().textContent).not.toContain("Bot token");
  });

  it("opens the form with the destination when editing", async () => {
    notifications.getAll.mockResolvedValue([destination()]);
    await mountList();

    findButton("Edit Sync alerts").click();
    await flushPromises();

    expect(dialog().textContent).toContain("Edit Sync alerts");
  });

  it("offers a retry when the list cannot be loaded", async () => {
    notifications.getAll.mockRejectedValueOnce(new Error("offline"));
    notifications.getAll.mockResolvedValueOnce([destination()]);
    await mountList();
    expect(bodyText()).toContain("Could not load your notifications.");

    findButton("Try again").click();
    await flushPromises();

    expect(cardFor("Sync alerts")).toBeTruthy();
  });
});
