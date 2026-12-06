import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia } from "pinia";
import { mountWithProviders } from "@/test/mountWithProviders";
import { createTestRouter } from "@/test/testRouter";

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

const mountSidebar = async (path = "/keys") => {
  const router = await createTestRouter(path);
  const mounted = mountWithProviders(AppSidebar, {}, new QueryClient(), createPinia(), [router]);
  await flushPromises();
  return { ...mounted, router };
};

const versionLink = (): HTMLAnchorElement => {
  const link = [...document.querySelectorAll<HTMLAnchorElement>("a")].find((candidate) =>
    candidate.textContent?.includes("what's new"),
  );
  if (!link) throw new Error("No version link");
  return link;
};

const accessibleName = (element: HTMLElement): string =>
  (element.textContent ?? "").replace(/\s+/g, " ").trim();

describe("AppSidebar version link", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(api).forEach((mock) => mock.mockReset());
    api.getConfig.mockResolvedValue({ version: "1.8.1" });
    api.latest.mockResolvedValue(new Response(null, { status: 204 }));
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("links the version to the what's new page", async () => {
    await mountSidebar();

    expect(versionLink().getAttribute("href")).toBe("/whats-new");
    expect(accessibleName(versionLink())).toBe("Version v1.8.1, what's new");
    expect(versionLink().getAttribute("aria-current")).toBeNull();
  });

  it("marks the version link as the current page on what's new", async () => {
    await mountSidebar("/whats-new");

    expect(versionLink().getAttribute("aria-current")).toBe("page");
  });

  it("says in words when an update is available", async () => {
    api.latest.mockResolvedValue({
      tag_name: "v1.9.0",
      html_url: "https://github.com/SyncYomi/SyncYomi/releases/tag/v1.9.0",
    });

    await mountSidebar();

    expect(accessibleName(versionLink())).toBe("Version v1.8.1, Update available, what's new");
  });

  it.each(["dev", "develop", "master", "latest"])(
    "does not ask about updates for the %j build the server never checks",
    async (version) => {
      api.getConfig.mockResolvedValue({ version });
      api.latest.mockResolvedValue({ tag_name: "v1.9.0", html_url: "https://github.com/SyncYomi/SyncYomi" });

      await mountSidebar();

      expect(api.latest).not.toHaveBeenCalled();
      expect(accessibleName(versionLink())).toBe(`Version ${version}, what's new`);
    },
  );

  it("tells the menu it navigated when the version is followed", async () => {
    const { wrapper } = await mountSidebar();

    versionLink().click();
    await flushPromises();

    expect(wrapper.findComponent(AppSidebar).emitted("navigate")).toHaveLength(1);
  });
});

describe("AppSidebar navigation", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(api).forEach((mock) => mock.mockReset());
    api.getConfig.mockResolvedValue({ version: "1.8.1" });
    api.latest.mockResolvedValue(new Response(null, { status: 204 }));
  });

  it("opens with the overview and marks it as the current page there", async () => {
    await mountSidebar("/overview");

    const links = [...document.querySelectorAll<HTMLAnchorElement>("nav[aria-label='Main'] a")];
    expect(links.map((link) => link.textContent?.trim())).toEqual([
      "Overview",
      "API keys",
      "Logs",
      "Notifications",
      "Settings",
    ]);
    expect(links[0]?.getAttribute("href")).toBe("/overview");
    expect(links[0]?.getAttribute("aria-current")).toBe("page");
  });
});
