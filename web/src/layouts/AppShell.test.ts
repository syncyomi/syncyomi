import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createMemoryHistory, RouterView } from "vue-router";
import { createPinia, setActivePinia } from "pinia";
import { VueQueryPlugin } from "@tanstack/vue-query";
import { defineComponent, h, type Component } from "vue";
import { useAuthStore } from "@/store/auth/authStore";
import { Toaster } from "@/components/ui/sonner";

const mocks = vi.hoisted(() => {
  window.APP = { baseUrl: "/" };
  return { getConfig: vi.fn(), logout: vi.fn(), changelog: vi.fn() };
});
vi.mock("@/api/APIClient", () => ({
  APIClient: {
    config: { get: mocks.getConfig },
    auth: { logout: mocks.logout },
    changelog: { get: mocks.changelog },
  },
}));

import { createAppRouter } from "@/router";

const SCREEN_STUBS = Object.fromEntries(
  [
    "KeyList",
    "NewKeyDialog",
    "LiveLogViewer",
    "LogFiles",
    "LogLevelSetting",
    "NotificationList",
    "ServerSettings",
    "PasswordSettings",
    "PasskeySettings",
  ].map((name) => [name, { name, template: "<div />" }]),
);

const Root = defineComponent({
  render: () => [h(RouterView), h(Toaster)],
});

const mountAt = async (path: string, stubs: Record<string, Component> = SCREEN_STUBS) => {
  const pinia = createPinia();
  setActivePinia(pinia);
  useAuthStore().login("kaiser");
  const router = createAppRouter(createMemoryHistory());
  await router.push(path);
  const wrapper = mount(Root, {
    attachTo: document.body,
    global: {
      plugins: [router, pinia, VueQueryPlugin],
      stubs,
    },
  });
  await flushPromises();
  return { wrapper, router };
};

const stubViewportWidth = (initiallyWide: boolean) => {
  let wide = initiallyWide;
  const widthListeners = new Set<(event: { matches: boolean }) => void>();
  vi.spyOn(window, "matchMedia").mockImplementation((query: string) => {
    const tracksWidth = query.includes("min-width");
    return {
      get matches() {
        return tracksWidth && wide;
      },
      media: query,
      addEventListener: (_type: string, listener: (event: { matches: boolean }) => void) => {
        if (tracksWidth) widthListeners.add(listener);
      },
      removeEventListener: (_type: string, listener: (event: { matches: boolean }) => void) => {
        widthListeners.delete(listener);
      },
    } as unknown as MediaQueryList;
  });
  return (nextWide: boolean) => {
    wide = nextWide;
    widthListeners.forEach((listener) => listener({ matches: nextWide }));
  };
};

const openMenu = async (wrapper: Awaited<ReturnType<typeof mountAt>>["wrapper"]) => {
  await wrapper.get("button[aria-label='Open menu']").trigger("click");
  await flushPromises();
  const dialog = document.querySelector<HTMLElement>("[role='dialog']");
  if (!dialog) throw new Error("Menu did not open");
  return dialog;
};

const menuIsOpen = () => document.querySelector("[role='dialog']") !== null;

const signOutButton = (wrapper: Awaited<ReturnType<typeof mountAt>>["wrapper"]) => {
  const button = wrapper.findAll("button").find((b) => b.text() === "Sign out");
  if (!button) throw new Error("Sign out button not rendered");
  return button;
};

describe("AppShell", () => {
  beforeEach(() => {
    localStorage.clear();
    document.body.replaceChildren();
    Object.values(mocks).forEach((mock) => mock.mockReset());
    mocks.getConfig.mockResolvedValue({ version: "1.8.1" });
    mocks.changelog.mockResolvedValue({
      current_version: "1.9.0",
      releases: [
        {
          version: "1.9.0",
          date: "2026-12-06",
          entries: [{ type: "feature", text: "Source categories now sync.", author: "kaiserbh", pr: 382, first_contribution: false }],
        },
      ],
    });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("skips to the main content without leaving the page", async () => {
    const { wrapper, router } = await mountAt("/keys");

    const click = new MouseEvent("click", { bubbles: true, cancelable: true });
    wrapper.get("a[href='#main-content']").element.dispatchEvent(click);
    await flushPromises();

    expect(click.defaultPrevented).toBe(true);
    expect(router.currentRoute.value.fullPath).toBe("/keys");
    expect(document.activeElement?.id).toBe("main-content");
  });

  it("closes the menu when the current page's link is chosen", async () => {
    const { wrapper } = await mountAt("/keys");
    const menu = await openMenu(wrapper);

    menu.querySelector<HTMLElement>("a[href='/keys']")?.click();

    await vi.waitFor(() => expect(menuIsOpen()).toBe(false));
  });

  it("closes the menu when the window widens to the sidebar layout", async () => {
    const setWide = stubViewportWidth(false);
    const { wrapper } = await mountAt("/keys");
    await openMenu(wrapper);

    setWide(true);

    await vi.waitFor(() => expect(menuIsOpen()).toBe(false));
    await vi.waitFor(() => expect(document.activeElement?.tagName).toBe("H1"));
  });

  it("links to the five pages", async () => {
    const { wrapper } = await mountAt("/logs");

    const links = wrapper.findAll("nav[aria-label='Main'] a");
    expect(links.map((link) => [link.text(), link.attributes("href")])).toEqual([
      ["Overview", "/overview"],
      ["API keys", "/keys"],
      ["Logs", "/logs"],
      ["Notifications", "/notifications"],
      ["Settings", "/settings"],
    ]);
  });

  it("marks only the current page's link", async () => {
    const { wrapper } = await mountAt("/logs");

    const current = wrapper.findAll("nav[aria-label='Main'] a[aria-current='page']");
    expect(current.map((link) => link.text())).toEqual(["Logs"]);
  });

  it("shows the signed-in user and the server version", async () => {
    const { wrapper } = await mountAt("/keys");

    expect(wrapper.text()).toContain("kaiser");
    expect(wrapper.text()).toContain("v1.8.1");
  });

  it("renders the page heading and its description", async () => {
    const { wrapper } = await mountAt("/notifications");

    expect(wrapper.get("main h1").text()).toBe("Notifications");
    expect(wrapper.get("main p").text()).toBe(
      "Get a message when a sync starts, finishes or fails.",
    );
  });

  it("moves focus to the new page's heading after navigation", async () => {
    const { wrapper } = await mountAt("/keys");

    await wrapper.get("nav[aria-label='Main'] a[href='/settings']").trigger("click");

    await vi.waitFor(() => expect(document.activeElement?.tagName).toBe("H1"));
    expect(document.activeElement?.textContent?.trim()).toBe("Settings");
  });

  it("leaves focus where the new page put it", async () => {
    const FocusingList = {
      name: "KeyList",
      template: '<h2 ref="card" tabindex="-1">phone</h2>',
      mounted(this: { $refs: { card: HTMLElement } }) {
        this.$refs.card.focus();
      },
    };
    const { router } = await mountAt("/logs", { ...SCREEN_STUBS, KeyList: FocusingList });

    await router.push("/keys?key=phone");
    await flushPromises();

    await vi.waitFor(() => expect(document.activeElement?.tagName).toBe("H2"));
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(document.activeElement?.textContent?.trim()).toBe("phone");
  });

  it("returns focus to the page heading when the update dialog closes and nothing had focus", async () => {
    localStorage.setItem("whatsNewSeenVersion", "1.8.1");
    await mountAt("/logs");
    const updated = document.querySelector<HTMLElement>("[role='dialog']");
    expect(updated?.textContent).toContain("SyncYomi is now on v1.9.0");

    const gotIt = [...(updated?.querySelectorAll("button") ?? [])].find((b) => b.textContent?.trim() === "Got it");
    gotIt?.click();
    await flushPromises();

    await vi.waitFor(() => expect(document.querySelector("[role='dialog']")).toBeNull());
    await vi.waitFor(() => expect(document.activeElement?.tagName).toBe("H1"));
    expect(document.activeElement?.textContent?.trim()).toBe("Logs");
  });

  it("signs out through the API and returns to login", async () => {
    mocks.logout.mockResolvedValue(undefined);
    const { wrapper, router } = await mountAt("/keys");

    await signOutButton(wrapper).trigger("click");

    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe("Login"));
    expect(mocks.logout).toHaveBeenCalledOnce();
    expect(useAuthStore().isAuthenticated).toBe(false);
  });

  it("keeps the user signed in and says so when sign out fails", async () => {
    mocks.logout.mockRejectedValue(new Error("offline"));
    const { wrapper, router } = await mountAt("/keys");

    await signOutButton(wrapper).trigger("click");
    await flushPromises();
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain("Could not sign out. Try again."),
    );

    expect(useAuthStore().isAuthenticated).toBe(true);
    expect(router.currentRoute.value.path).toBe("/keys");
  });
});
