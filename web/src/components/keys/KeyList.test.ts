import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { ApiError } from "@/api/ApiError";
import { bodyText, dialog, findButton, mountWithProviders } from "@/test/mountWithProviders";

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

const mountList = async (queryClient = new QueryClient(), props: Record<string, unknown> = {}) => {
  const mounted = mountWithProviders(KeyList, props, queryClient);
  await flushPromises();
  return mounted;
};

const deleteKey = async (name: string) => {
  const menu = findButton(`More actions for ${name}`);
  menu.focus();
  menu.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
  await flushPromises();
  [...document.querySelectorAll<HTMLElement>("[role='menuitem']")]
    .find((item) => item.textContent?.trim() === "Delete key")
    ?.click();
  await flushPromises();
  findButton("Delete key", dialog()).click();
  await flushPromises();
};

const cardFor = (name: string): HTMLElement => {
  const heading = [...document.querySelectorAll("h2")].find((h) => h.textContent?.trim() === name);
  const card = heading?.closest("section");
  if (!card) throw new Error(`No card for ${name}`);
  return card;
};

const disclosure = (name: string) => findButton(/ details for /, cardFor(name));

describe("KeyList", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(sync).forEach((mock) => mock.mockReset());
    Object.values(apikeys).forEach((mock) => mock.mockReset());
    sync.status.mockRejectedValue(new ApiError("", 404));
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
    expect(document.querySelector("[role='status']")?.textContent).toContain("Loading API keys");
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

  it("opens and focuses the key a link names", async () => {
    apikeys.getAll.mockResolvedValue([apiKey("phone", "key-1"), apiKey("family", "key-2")]);
    const scrolled = vi.spyOn(HTMLElement.prototype, "scrollIntoView");

    await mountList(new QueryClient(), { focusKey: "family" });

    expect(disclosure("family").getAttribute("aria-expanded")).toBe("true");
    expect(disclosure("phone").getAttribute("aria-expanded")).toBe("false");
    await vi.waitFor(() => expect(document.activeElement?.textContent?.trim()).toBe("family"));
    expect(document.activeElement?.tagName).toBe("H2");
    expect(scrolled).toHaveBeenCalled();
  });

  it("opens every key that shares the linked name and focuses the first", async () => {
    apikeys.getAll.mockResolvedValue([apiKey("phone", "key-1"), apiKey("phone", "key-2"), apiKey("family", "key-3")]);

    await mountList(new QueryClient(), { focusKey: "phone" });

    const phones = [...document.querySelectorAll("section")].filter((card) => card.querySelector("h2")?.textContent?.trim() === "phone");
    expect(phones.map((card) => findButton(/ details for /, card).getAttribute("aria-expanded"))).toEqual(["true", "true"]);
    await vi.waitFor(() => expect(document.activeElement).toBe(phones[0]?.querySelector("h2")));
  });

  it("falls back to the usual layout when the linked key does not exist", async () => {
    apikeys.getAll.mockResolvedValue([apiKey("phone", "key-1"), apiKey("family", "key-2")]);

    await mountList(new QueryClient(), { focusKey: "gone" });

    expect(disclosure("phone").getAttribute("aria-expanded")).toBe("false");
    expect(disclosure("family").getAttribute("aria-expanded")).toBe("false");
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

  it("keeps a single open key open when a second key is added", async () => {
    apikeys.getAll.mockResolvedValue([apiKey("phone", "key-1")]);
    const queryClient = new QueryClient();
    await mountList(queryClient);

    apikeys.getAll.mockResolvedValue([apiKey("phone", "key-1"), apiKey("family", "key-2")]);
    await queryClient.invalidateQueries({ queryKey: ["apiKeys"] });
    await flushPromises();

    expect(disclosure("phone").getAttribute("aria-expanded")).toBe("true");
    expect(disclosure("family").getAttribute("aria-expanded")).toBe("false");
  });

  it("moves focus to the next key after one is deleted", async () => {
    apikeys.getAll.mockResolvedValue([apiKey("phone", "key-1"), apiKey("family", "key-2")]);
    apikeys.delete.mockResolvedValue(undefined);
    await mountList();

    apikeys.getAll.mockResolvedValue([apiKey("family", "key-2")]);
    await deleteKey("phone");

    await vi.waitFor(() => expect(document.activeElement?.textContent?.trim()).toBe("family"));
    expect(document.activeElement?.tagName).toBe("H2");
  });

  it("says when the last key is gone so the page can take focus", async () => {
    apikeys.getAll.mockResolvedValue([apiKey("phone", "key-1")]);
    apikeys.delete.mockResolvedValue(undefined);
    const onEmptied = vi.fn();
    await mountList(new QueryClient(), { onEmptied });

    apikeys.getAll.mockResolvedValue([]);
    await deleteKey("phone");

    await vi.waitFor(() => expect(onEmptied).toHaveBeenCalled());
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
