import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia } from "pinia";
import { defineComponent, h } from "vue";
import { mountWithProviders } from "@/test/mountWithProviders";
import { createTestRouter } from "@/test/testRouter";
import { SidebarProvider } from "@/components/ui/sidebar";

const { api } = vi.hoisted(() => ({
  api: { getConfig: vi.fn(), latest: vi.fn(), logout: vi.fn(), keys: vi.fn(), status: vi.fn() },
}));

vi.mock("@/api/APIClient", () => ({
  APIClient: {
    config: { get: api.getConfig },
    updates: { getLatestRelease: api.latest },
    auth: { logout: api.logout },
    apikeys: { getAll: api.keys },
    sync: { status: api.status },
  },
}));

import AppSidebar from "./AppSidebar.vue";

const NEW_RELEASE = { tag_name: "v1.9.0", html_url: "https://github.com/SyncYomi/SyncYomi/releases/tag/v1.9.0" };

const InProvider = defineComponent({
  props: { open: { type: Boolean, default: true } },
  setup: (props) => () => h(SidebarProvider, { defaultOpen: props.open }, () => h(AppSidebar)),
});

const mountSidebar = async (path = "/keys", { open = true, queryClient = new QueryClient() } = {}) => {
  const router = await createTestRouter(path);
  const mounted = mountWithProviders(InProvider, { open }, queryClient, createPinia(), [router]);
  await flushPromises();
  return { ...mounted, router };
};

const accessibleName = (element: Element | null | undefined): string =>
  (element?.textContent ?? "").replace(/\s+/g, " ").trim();

const brandLink = (): HTMLAnchorElement => {
  const link = document.querySelector<HTMLAnchorElement>("[data-sidebar='header'] a");
  if (!link) throw new Error("No brand link");
  return link;
};

const whatsNewLink = (): HTMLAnchorElement => {
  const link = document.querySelector<HTMLAnchorElement>("nav[aria-label='More'] a");
  if (!link) throw new Error("No what's new link");
  return link;
};

const keysLink = (): HTMLAnchorElement => {
  const link = document.querySelector<HTMLAnchorElement>("nav[aria-label='Main'] a[href='/keys']");
  if (!link) throw new Error("No API keys link");
  return link;
};

const keysBadge = (): Element | null => document.querySelector("nav[aria-label='Main'] [data-sidebar='menu-badge']");

const apiKey = (key: string): APIKey => ({ name: key, key, scopes: [], created_at: new Date("2026-12-01T09:00:00Z") });

const syncStatus = (extra: Partial<SyncStatus>): SyncStatus => ({
  last_synced_at: "2026-12-07T14:00:00Z",
  last_event_at: "2026-12-07T14:00:00Z",
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_device: "Pixel",
  last_message: "",
  data_size: 0,
  data_updated_at: null,
  ...extra,
});

const clientKnowing = (statuses: Record<string, SyncStatus>, updatedAt = Date.now()): QueryClient => {
  const queryClient = new QueryClient();
  queryClient.setQueryData(["apiKeys"], Object.keys(statuses).map(apiKey));
  for (const [key, status] of Object.entries(statuses)) {
    queryClient.setQueryData(["syncStatus", key], status, { updatedAt });
  }
  return queryClient;
};

const whatsNewBadge = (): Element | null => document.querySelector("nav[aria-label='More'] [data-sidebar='menu-badge']");

describe("AppSidebar", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(api).forEach((mock) => mock.mockReset());
    api.getConfig.mockResolvedValue({ version: "1.8.1" });
    api.latest.mockResolvedValue(new Response(null, { status: 204 }));
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  describe("brand", () => {
    it("links the name and version to the overview", async () => {
      await mountSidebar();

      expect(brandLink().getAttribute("href")).toBe("/overview");
      expect(accessibleName(brandLink())).toBe("SyncYomi version v1.8.1");
    });

    it("sets the app name in the theme's heading font", async () => {
      await mountSidebar();

      const name = [...brandLink().querySelectorAll("span")].find((span) => span.textContent === "SyncYomi");
      expect(name?.classList.contains("font-heading")).toBe(true);
    });

    it("keeps the version under the name when an update is available", async () => {
      api.latest.mockResolvedValue(NEW_RELEASE);

      await mountSidebar();

      expect(accessibleName(brandLink())).toBe("SyncYomi version v1.8.1");
    });

    it.each(["dev", "develop", "master", "latest"])(
      "does not ask about updates for the %j build the server never checks",
      async (version) => {
        api.getConfig.mockResolvedValue({ version });
        api.latest.mockResolvedValue(NEW_RELEASE);

        await mountSidebar();

        expect(api.latest).not.toHaveBeenCalled();
        expect(accessibleName(brandLink())).toBe(`SyncYomi version ${version}`);
        expect(whatsNewBadge()).toBeNull();
      },
    );
  });

  describe("navigation", () => {
    it("lists the five pages with the overview first and marks the current one", async () => {
      await mountSidebar("/overview");

      const links = [...document.querySelectorAll<HTMLAnchorElement>("nav[aria-label='Main'] a")];
      expect(links.map((link) => accessibleName(link))).toEqual([
        "Overview",
        "API keys",
        "Logs",
        "Notifications",
        "Settings",
      ]);
      expect(links.map((link) => link.getAttribute("aria-current"))).toEqual(["page", null, null, null, null]);
      expect(links.map((link) => link.dataset.active)).toEqual(["true", "false", "false", "false", "false"]);
    });

    it("shows an icon on every page link without adding to its name", async () => {
      await mountSidebar();

      const icons = [...document.querySelectorAll("nav a svg")];
      expect(icons).toHaveLength(6);
      expect(icons.every((icon) => icon.getAttribute("aria-hidden") === "true")).toBe(true);
    });

    it("keeps what's new apart from the main pages", async () => {
      await mountSidebar("/whats-new");

      expect(whatsNewLink().getAttribute("href")).toBe("/whats-new");
      expect(accessibleName(whatsNewLink())).toBe("What's new");
      expect(whatsNewLink().getAttribute("aria-current")).toBe("page");
    });

    it("badges what's new when an update is available", async () => {
      api.latest.mockResolvedValue(NEW_RELEASE);

      await mountSidebar();

      expect(accessibleName(whatsNewBadge())).toBe("Update");
      expect(whatsNewBadge()?.getAttribute("aria-hidden")).toBe("true");
      expect(accessibleName(whatsNewLink())).toBe("What's new (update available)");
    });

    it("gives what's new no badge without a known update", async () => {
      await mountSidebar();

      expect(whatsNewBadge()).toBeNull();
    });

    it("badges API keys with the syncs the app already knows about", async () => {
      const queryClient = clientKnowing({ key1: syncStatus({ syncing: 1 }), key2: syncStatus({ syncing: 2 }) });

      await mountSidebar("/overview", { queryClient });

      expect(accessibleName(keysBadge())).toBe("3 syncing");
      expect(keysBadge()?.getAttribute("aria-hidden")).toBe("true");
      expect(accessibleName(keysLink())).toBe("API keys (3 syncing)");
    });

    it("styles the syncing badge like the update badge", async () => {
      api.latest.mockResolvedValue(NEW_RELEASE);

      await mountSidebar("/overview", { queryClient: clientKnowing({ key1: syncStatus({ syncing: 1 }) }) });

      const pill = (badge: Element | null) => badge?.querySelector("[data-slot='badge']")?.className;
      expect(pill(keysBadge())).toBeTruthy();
      expect(pill(keysBadge())).toBe(pill(whatsNewBadge()));
      expect(keysBadge()?.className).toBe(whatsNewBadge()?.className);
    });

    it("counts a running sync on a server that does not count them", async () => {
      const running = syncStatus({ last_status: "running", last_event_at: new Date().toISOString() });

      await mountSidebar("/overview", { queryClient: clientKnowing({ key1: running }) });

      expect(accessibleName(keysBadge())).toBe("1 syncing");
    });

    it("gives API keys no badge while nothing syncs", async () => {
      await mountSidebar("/overview", { queryClient: clientKnowing({ key1: syncStatus({ syncing: 0 }) }) });

      expect(keysBadge()).toBeNull();
      expect(accessibleName(keysLink())).toBe("API keys");
    });

    it("keeps the badge on any page by rechecking only the keys that are syncing", async () => {
      vi.useFakeTimers();
      const known = clientKnowing({ key1: syncStatus({ syncing: 1 }), key2: syncStatus({ syncing: 0 }) });
      api.status.mockResolvedValue(syncStatus({ syncing: 1 }));
      await mountSidebar("/logs", { queryClient: known });
      expect(api.status).not.toHaveBeenCalled();

      await vi.advanceTimersByTimeAsync(15_000);
      await flushPromises();
      expect(api.status.mock.calls).toEqual([["key1"]]);
      expect(accessibleName(keysBadge())).toBe("1 syncing");

      await vi.advanceTimersByTimeAsync(15_000);
      await flushPromises();
      expect(api.status).toHaveBeenCalledTimes(2);
    });

    it("drops the badge and stops rechecking once the sync is over", async () => {
      vi.useFakeTimers();
      api.status.mockResolvedValue(syncStatus({ syncing: 0 }));
      await mountSidebar("/settings", { queryClient: clientKnowing({ key1: syncStatus({ syncing: 1 }) }) });

      await vi.advanceTimersByTimeAsync(15_000);
      await flushPromises();
      expect(keysBadge()).toBeNull();

      await vi.advanceTimersByTimeAsync(60_000);
      await flushPromises();
      expect(api.status).toHaveBeenCalledTimes(1);
    });

    it("leaves a status alone that a page has just refreshed", async () => {
      vi.useFakeTimers();
      const known = clientKnowing({ key1: syncStatus({ syncing: 1 }) });
      await mountSidebar("/keys", { queryClient: known });

      await vi.advanceTimersByTimeAsync(10_000);
      known.setQueryData(["syncStatus", "key1"], syncStatus({ syncing: 1 }));
      await vi.advanceTimersByTimeAsync(5_000);
      await flushPromises();

      expect(api.status).not.toHaveBeenCalled();
    });

    it("asks the server for nothing while no key is syncing", async () => {
      vi.useFakeTimers();
      await mountSidebar("/logs", { queryClient: clientKnowing({ key1: syncStatus({ syncing: 0 }) }) });

      await vi.advanceTimersByTimeAsync(60_000);
      await flushPromises();

      expect(api.keys).not.toHaveBeenCalled();
      expect(api.status).not.toHaveBeenCalled();
    });

    it("adds no tooltips to the links while the sidebar is expanded", async () => {
      await mountSidebar();

      const links = [...document.querySelectorAll<HTMLAnchorElement>("nav a")];
      expect(links).toHaveLength(6);
      expect(links.filter((link) => link.dataset.slot === "tooltip-trigger")).toEqual([]);
    });

    it("gives every link a tooltip once the sidebar is collapsed to icons", async () => {
      await mountSidebar("/keys", { open: false });

      const links = [...document.querySelectorAll<HTMLAnchorElement>("nav a")];
      expect(links.map((link) => link.dataset.slot)).toEqual(Array(6).fill("tooltip-trigger"));
    });
  });
});
