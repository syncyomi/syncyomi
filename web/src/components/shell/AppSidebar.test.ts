import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia } from "pinia";
import { defineComponent, h } from "vue";
import { mountWithProviders } from "@/test/mountWithProviders";
import { createTestRouter } from "@/test/testRouter";
import { SidebarProvider } from "@/components/ui/sidebar";

const { api } = vi.hoisted(() => ({
  api: { getConfig: vi.fn(), latest: vi.fn(), logout: vi.fn() },
}));

vi.mock("@/api/APIClient", () => ({
  APIClient: {
    config: { get: api.getConfig },
    updates: { getLatestRelease: api.latest },
    auth: { logout: api.logout },
  },
}));

import AppSidebar from "./AppSidebar.vue";

const NEW_RELEASE = { tag_name: "v1.9.0", html_url: "https://github.com/SyncYomi/SyncYomi/releases/tag/v1.9.0" };

const InProvider = defineComponent({
  props: { open: { type: Boolean, default: true } },
  setup: (props) => () => h(SidebarProvider, { defaultOpen: props.open }, () => h(AppSidebar)),
});

const mountSidebar = async (path = "/keys", { open = true } = {}) => {
  const router = await createTestRouter(path);
  const mounted = mountWithProviders(InProvider, { open }, new QueryClient(), createPinia(), [router]);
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

const whatsNewBadge = (): Element | null => document.querySelector("nav[aria-label='More'] [data-sidebar='menu-badge']");

describe("AppSidebar", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(api).forEach((mock) => mock.mockReset());
    api.getConfig.mockResolvedValue({ version: "1.8.1" });
    api.latest.mockResolvedValue(new Response(null, { status: 204 }));
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  describe("brand", () => {
    it("links the name and version to the overview", async () => {
      await mountSidebar();

      expect(brandLink().getAttribute("href")).toBe("/overview");
      expect(accessibleName(brandLink())).toBe("SyncYomi version v1.8.1");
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
