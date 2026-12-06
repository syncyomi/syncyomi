import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { bodyText, findButton, mountWithToaster } from "./testHarness";

const { apikeys, sync } = vi.hoisted(() => ({
  apikeys: { getAll: vi.fn(), delete: vi.fn() },
  sync: {
    status: vi.fn(),
    devices: vi.fn(),
    history: vi.fn(),
    restore: vi.fn(),
    deleteDevice: vi.fn(),
    downloadHistoryUrl: vi.fn(() => "/download"),
  },
}));

vi.mock("@/api/APIClient", () => ({ APIClient: { apikeys, sync } }));

import KeyList from "./KeyList.vue";

const apiKey = (name: string, key: string): APIKey => ({
  name,
  key,
  scopes: [],
  created_at: new Date(),
});

const mountList = async (queryClient = new QueryClient()) => {
  const mounted = mountWithToaster(KeyList, {}, queryClient);
  await flushPromises();
  return mounted;
};

const cardFor = (name: string): HTMLElement => {
  const heading = [...document.querySelectorAll("h2")].find((h) => h.textContent?.trim() === name);
  const card = heading?.closest("section");
  if (!card) throw new Error(`No card for ${name}`);
  return card;
};

const disclosure = (name: string) => findButton(/details$/, cardFor(name));

describe("KeyList", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(sync).forEach((mock) => mock.mockReset());
    Object.values(apikeys).forEach((mock) => mock.mockReset());
    sync.status.mockRejectedValue(new Error("404"));
    sync.devices.mockResolvedValue([]);
    sync.history.mockResolvedValue([]);
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows placeholders while the keys load", async () => {
    apikeys.getAll.mockReturnValue(new Promise(() => {}));

    await mountList();

    expect(document.querySelectorAll("[data-slot='skeleton']").length).toBeGreaterThan(0);
    expect(document.querySelector("[aria-busy='true']")).not.toBeNull();
  });

  it("opens a single key's details from the start", async () => {
    apikeys.getAll.mockResolvedValue([apiKey("phone", "key-1")]);

    await mountList();

    expect(disclosure("phone").getAttribute("aria-expanded")).toBe("true");
    expect(sync.devices).toHaveBeenCalledWith("key-1");
  });

  it("starts several keys collapsed and loads status, not details, for each", async () => {
    apikeys.getAll.mockResolvedValue([apiKey("phone", "key-1"), apiKey("family", "key-2")]);

    await mountList();

    expect(disclosure("phone").getAttribute("aria-expanded")).toBe("false");
    expect(disclosure("family").getAttribute("aria-expanded")).toBe("false");
    expect(sync.status).toHaveBeenCalledWith("key-1");
    expect(sync.status).toHaveBeenCalledWith("key-2");
    expect(sync.devices).not.toHaveBeenCalled();
  });

  it("keeps each key's expansion while the list reloads", async () => {
    apikeys.getAll.mockResolvedValue([apiKey("phone", "key-1"), apiKey("family", "key-2")]);
    const queryClient = new QueryClient();
    await mountList(queryClient);

    disclosure("family").click();
    await flushPromises();
    await queryClient.invalidateQueries({ queryKey: ["apiKeys"] });
    await flushPromises();

    expect(disclosure("family").getAttribute("aria-expanded")).toBe("true");
    expect(disclosure("phone").getAttribute("aria-expanded")).toBe("false");
  });

  it("explains how to start when there are no keys", async () => {
    apikeys.getAll.mockResolvedValue([]);

    await mountList();

    expect(bodyText()).toContain("No API keys yet");
  });

  it("offers a retry when the keys cannot be loaded", async () => {
    apikeys.getAll.mockRejectedValueOnce(new Error("offline"));
    apikeys.getAll.mockResolvedValueOnce([apiKey("phone", "key-1")]);
    await mountList();
    expect(bodyText()).toContain("Could not load your API keys.");

    findButton("Try again").click();
    await flushPromises();

    expect(cardFor("phone")).toBeTruthy();
  });
});
