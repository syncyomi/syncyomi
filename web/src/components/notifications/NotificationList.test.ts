import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { ApiError } from "@/api/ApiError";
import type { Notification } from "@/types/Notification";
import { bodyText, dialog, findButton, isDialogOpen, mountWithProviders } from "@/test/mountWithProviders";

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

const mountList = async (props: Record<string, unknown> = {}) => {
  const mounted = mountWithProviders(NotificationList, props);
  await flushPromises();
  return mounted;
};

const cardFor = (name: string): HTMLElement => {
  const title = [...document.querySelectorAll("h2")].find((h) => h.textContent?.trim() === name);
  const card = title?.closest("section");
  if (!card) throw new Error(`No card for ${name}`);
  return card;
};

const addCardText = (): string => {
  const picker = document.querySelector("[data-type-option]")?.closest("section");
  const header = picker?.querySelector("[data-slot='card-header']");
  return [...(header?.children ?? [])].map((line) => line.textContent?.trim()).join(" ");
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

  it("offers every supported type when there are none", async () => {
    notifications.getAll.mockResolvedValue([]);

    await mountList();

    expect(addCardText()).toBe("No notifications yet Choose where to send messages.");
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
    expect(cardFor("Phone push").textContent).toContain("ntfy · off");
    expect(cardFor("Phone push").textContent).toContain("No events chosen");
    expect(addCardText()).toBe("Add another");
    expect(document.querySelectorAll("[data-type-option]")).toHaveLength(5);
  });

  it("marks a quiet destination after its type, next to off", async () => {
    notifications.getAll.mockResolvedValue([
      destination({ id: 1, name: "Sync alerts", quiet_routine: true }),
      destination({ id: 2, name: "Phone push", type: "NTFY", enabled: false, quiet_routine: true }),
      destination({ id: 3, name: "Loud hook", type: "WEBHOOK", quiet_routine: false }),
    ]);

    await mountList();

    expect(cardFor("Sync alerts").textContent).toContain("Discord · quiet");
    expect(cardFor("Phone push").textContent).toContain("ntfy · quiet · off");
    expect(cardFor("Loud hook").textContent).not.toContain("quiet");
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

  it("turns a destination off from the On text next to its switch", async () => {
    notifications.getAll.mockResolvedValue([destination()]);
    notifications.update.mockResolvedValue(undefined);
    await mountList();
    const label = [...cardFor("Sync alerts").querySelectorAll("label")].find(
      (candidate) => candidate.textContent?.trim() === "On",
    );
    expect(toggleFor("Sync alerts").id).not.toBe("");
    expect(label?.htmlFor).toBe(toggleFor("Sync alerts").id);
    expect(toggleFor("Sync alerts").getAttribute("aria-label")).toBe("Send to Sync alerts");

    label?.click();
    await flushPromises();

    expect(notifications.update).toHaveBeenCalledWith(expect.objectContaining({ id: 1, enabled: false }));
  });

  it("never sends two changes for one notification at the same time", async () => {
    notifications.getAll.mockResolvedValue([destination()]);
    const pending: Array<() => void> = [];
    notifications.update.mockImplementation(
      () =>
        new Promise<void>((resolve) => {
          pending.push(resolve);
        }),
    );
    await mountList();

    toggleFor("Sync alerts").click();
    await flushPromises();
    toggleFor("Sync alerts").click();
    await flushPromises();
    expect(notifications.update).toHaveBeenCalledTimes(1);

    pending[0]?.();
    await flushPromises();
    await vi.waitFor(() => expect(notifications.update).toHaveBeenCalledTimes(2));
    expect(notifications.update.mock.calls[1]?.[0]).toEqual(expect.objectContaining({ enabled: true }));
  });

  it("ties the event list to its Sends when label", async () => {
    notifications.getAll.mockResolvedValue([destination()]);

    await mountList();

    const list = cardFor("Sync alerts").querySelector("ul");
    const labelId = list?.getAttribute("aria-labelledby") ?? "";
    expect(document.getElementById(labelId)?.textContent?.trim()).toBe("Sends when");
  });

  it("moves focus to the next notification after one is deleted", async () => {
    notifications.getAll.mockResolvedValue([destination(), destination({ id: 2, name: "Phone push", type: "NTFY" })]);
    notifications.delete.mockResolvedValue(undefined);
    await mountList();

    notifications.getAll.mockResolvedValue([destination({ id: 2, name: "Phone push", type: "NTFY" })]);
    findButton("Edit Sync alerts").click();
    await flushPromises();
    findButton("Delete", dialog()).click();
    await flushPromises();
    const confirm = document.querySelector<HTMLElement>("[role='alertdialog']") ?? document.body;
    findButton("Delete notification", confirm).click();
    await flushPromises();

    await vi.waitFor(() => expect(document.activeElement?.textContent?.trim()).toBe("Phone push"));
    expect(document.activeElement?.tagName).toBe("H2");
  });

  it("leaves focus alone when the list reloads after the refresh following a delete failed", async () => {
    notifications.getAll.mockResolvedValue([destination(), destination({ id: 2, name: "Phone push", type: "NTFY" })]);
    notifications.delete.mockResolvedValue(undefined);
    await mountList();
    notifications.getAll.mockRejectedValueOnce(new Error("offline"));
    findButton("Edit Sync alerts").click();
    await flushPromises();
    findButton("Delete", dialog()).click();
    await flushPromises();
    const confirm = document.querySelector<HTMLElement>("[role='alertdialog']") ?? document.body;
    findButton("Delete notification", confirm).click();
    await flushPromises();
    await vi.waitFor(() => expect(bodyText()).toContain("Could not load notifications."));

    notifications.getAll.mockResolvedValue([destination({ id: 2, name: "Phone push", type: "NTFY" })]);
    findButton("Try again").click();
    await flushPromises();

    await vi.waitFor(() => expect(cardFor("Phone push")).toBeTruthy());
    expect(document.activeElement?.tagName).not.toBe("H2");
  });

  it("says when the last notification is gone so the page can take focus", async () => {
    notifications.getAll.mockResolvedValue([destination()]);
    notifications.delete.mockResolvedValue(undefined);
    const onEmptied = vi.fn();
    await mountList({ onEmptied });

    notifications.getAll.mockResolvedValue([]);
    findButton("Edit Sync alerts").click();
    await flushPromises();
    findButton("Delete", dialog()).click();
    await flushPromises();
    const confirm = document.querySelector<HTMLElement>("[role='alertdialog']") ?? document.body;
    findButton("Delete notification", confirm).click();
    await flushPromises();

    await vi.waitFor(() => expect(onEmptied).toHaveBeenCalled());
  });

  it("sends a test to a saved destination", async () => {
    notifications.getAll.mockResolvedValue([destination()]);
    notifications.test.mockResolvedValue(undefined);
    await mountList();

    findButton("Send test to Sync alerts").click();
    await flushPromises();

    expect(notifications.test).toHaveBeenCalledWith(expect.objectContaining({ id: 1, webhook: SECRET }));
    await vi.waitFor(() => expect(bodyText()).toContain("Test sent to Sync alerts"));
  });

  it("reports a failed test without the destination's address", async () => {
    notifications.getAll.mockResolvedValue([destination()]);
    notifications.test.mockRejectedValue(
      new ApiError(JSON.stringify({ message: `bad status: 404 body: ${SECRET}` }), 500),
    );
    await mountList();

    findButton("Send test to Sync alerts").click();
    await flushPromises();

    await vi.waitFor(() =>
      expect(bodyText()).toContain("The service returned HTTP 404."),
    );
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

  it("returns focus to the picked type when the form closes without saving", async () => {
    notifications.getAll.mockResolvedValue([]);
    await mountList();
    const discord = findButton(/^Discord/);

    discord.focus();
    discord.click();
    await flushPromises();
    expect(dialog().textContent).toContain("New Discord notification");
    dialog().dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
    await flushPromises();

    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
    expect(document.activeElement).toBe(discord);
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
    expect(bodyText()).toContain("Could not load notifications.");

    findButton("Try again").click();
    await flushPromises();

    expect(cardFor("Sync alerts")).toBeTruthy();
  });
});
