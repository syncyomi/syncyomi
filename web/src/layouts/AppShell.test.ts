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
  return { getConfig: vi.fn(), logout: vi.fn(), changelog: vi.fn(), latest: vi.fn(), keys: vi.fn() };
});
vi.mock("@/api/APIClient", () => ({
  APIClient: {
    config: { get: mocks.getConfig },
    auth: {
      logout: mocks.logout,
      canOnboard: () => Promise.resolve(false),
      capabilities: () => Promise.resolve({ passkeys: false }),
    },
    changelog: { get: mocks.changelog },
    updates: { getLatestRelease: mocks.latest },
    apikeys: { getAll: mocks.keys },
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
    "FirstRun",
    "OverviewDashboard",
    "ReleaseHistory",
  ].map((name) => [name, { name, template: "<div />" }]),
);

const NEW_RELEASE = {
  tag_name: "v1.9.0",
  html_url: "https://github.com/SyncYomi/SyncYomi/releases/tag/v1.9.0",
};

const Root = defineComponent({
  render: () => [h(RouterView), h(Toaster)],
});

const mounted: { unmount: () => void }[] = [];

const blockStorage = () => {
  const blocked = () => {
    throw new DOMException("Storage is blocked", "SecurityError");
  };
  vi.spyOn(Storage.prototype, "getItem").mockImplementation(blocked);
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(blocked);
};

const mountAt = async (
  path: string,
  stubs: Record<string, Component> = SCREEN_STUBS,
  { storageBlocked = false } = {},
) => {
  const pinia = createPinia();
  setActivePinia(pinia);
  useAuthStore().login("kaiser");
  if (storageBlocked) blockStorage();
  const router = createAppRouter(createMemoryHistory());
  await router.push(path);
  const wrapper = mount(Root, {
    attachTo: document.body,
    global: {
      plugins: [router, pinia, VueQueryPlugin],
      stubs,
    },
  });
  mounted.push(wrapper);
  await flushPromises();
  return { wrapper, router };
};

const stubViewportWidth = (initiallyNarrow: boolean) => {
  let narrow = initiallyNarrow;
  const widthListeners = new Set<(event: { matches: boolean }) => void>();
  vi.spyOn(window, "matchMedia").mockImplementation((query: string) => {
    const tracksWidth = query.includes("max-width");
    return {
      get matches() {
        return tracksWidth && narrow;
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
  return (nextNarrow: boolean) => {
    narrow = nextNarrow;
    widthListeners.forEach((listener) => listener({ matches: nextNarrow }));
  };
};

const sidebarToggle = (): HTMLButtonElement => {
  const toggle = document.querySelector<HTMLButtonElement>("main > header button[aria-label='Toggle sidebar']");
  if (!toggle) throw new Error("No sidebar toggle in the page header");
  return toggle;
};

const desktopSidebar = (): HTMLElement => {
  const sidebar = document.querySelector<HTMLElement>("[data-slot='sidebar'][data-state]");
  if (!sidebar) throw new Error("No desktop sidebar");
  return sidebar;
};

const openSheet = async () => {
  sidebarToggle().click();
  await flushPromises();
  const sheet = document.querySelector<HTMLElement>("[role='dialog'][data-mobile='true']");
  if (!sheet) throw new Error("The sidebar sheet did not open");
  return sheet;
};

const sheetIsOpen = () => document.querySelector("[role='dialog'][data-mobile='true']") !== null;

const openUserMenu = async () => {
  const trigger = [...document.querySelectorAll<HTMLElement>("button[aria-haspopup='menu']")].find((button) =>
    button.textContent?.includes("kaiser"),
  );
  if (!trigger) throw new Error("No user menu button");
  trigger.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
  await flushPromises();
  return trigger;
};

const menuItem = (name: string): HTMLElement => {
  const item = [...document.querySelectorAll<HTMLElement>("[role='menuitem']")].find(
    (candidate) => candidate.textContent?.trim() === name,
  );
  if (!item) throw new Error(`No menu item ${name}`);
  return item;
};

const pageHeaderBar = (): HTMLElement => {
  const header = document.querySelector<HTMLElement>("main > header");
  if (!header) throw new Error("No page header bar");
  return header;
};

const textOf = (element: Element | null | undefined): string => (element?.textContent ?? "").replace(/\s+/g, " ").trim();


describe("AppShell", () => {
  beforeEach(() => {
    localStorage.clear();
    document.body.replaceChildren();
    Object.values(mocks).forEach((mock) => mock.mockReset());
    mocks.getConfig.mockResolvedValue({ version: "1.8.1" });
    mocks.latest.mockResolvedValue(new Response(null, { status: 204 }));
    mocks.keys.mockResolvedValue([]);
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
    mounted.splice(0).forEach((wrapper) => wrapper.unmount());
  });

  it("skips to the main content without leaving the page", async () => {
    const { wrapper, router } = await mountAt("/keys");

    const click = new MouseEvent("click", { bubbles: true, cancelable: true });
    wrapper.get("a[href='#main-content']").element.dispatchEvent(click);
    await flushPromises();

    expect(click.defaultPrevented).toBe(true);
    expect(router.currentRoute.value.fullPath).toBe("/keys");
    expect(document.activeElement?.id).toBe("main-content");
    expect(document.activeElement?.tagName).toBe("MAIN");
  });

  it("puts the skip link first in the tab order", async () => {
    await mountAt("/keys");

    const focusable = document.querySelector("a[href], button");

    expect(focusable?.getAttribute("href")).toBe("#main-content");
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
    expect(current[0]?.attributes("data-active")).toBe("true");
  });

  it("shows the signed-in user and the server version", async () => {
    const { wrapper } = await mountAt("/keys");

    expect(wrapper.text()).toContain("kaiser");
    expect(wrapper.text()).toContain("v1.8.1");
  });

  it.each([
    ["/overview", "Welcome to SyncYomi", "Two steps left to sync your library."],
    ["/keys", "API keys", "Devices that use the same key share one library."],
    ["/logs", "Logs", "Live server output and log files."],
    ["/notifications", "Notifications", "Get a message when a sync starts, finishes or fails."],
    ["/settings", "Settings", "Appearance, server details and sign-in methods."],
    ["/whats-new", "What's new", "Every change to SyncYomi, and who made it."],
  ])("puts the one h1 of %s in the header bar and its description at the top of the page", async (path, title, description) => {
    await mountAt(path);

    expect(document.querySelectorAll("h1")).toHaveLength(1);
    expect(textOf(pageHeaderBar().querySelector("h1"))).toBe(title);
    const sentence = document.querySelector("main > header ~ * p");
    expect(textOf(sentence)).toBe(description);
  });

  it("keeps the page's main action on the description row", async () => {
    await mountAt("/keys", {
      ...SCREEN_STUBS,
      NewKeyDialog: { name: "NewKeyDialog", template: "<button type='button'>New API key</button>" },
    });

    const sentence = document.querySelector("main > header ~ * p");
    const row = sentence?.parentElement;
    expect([...(row?.querySelectorAll("button") ?? [])].map((button) => textOf(button))).toEqual(["New API key"]);
  });

  it("moves focus to the new page's heading after navigation", async () => {
    const { wrapper } = await mountAt("/keys");

    await wrapper.get("nav[aria-label='Main'] a[href='/settings']").trigger("click");

    await vi.waitFor(() => expect(document.activeElement?.tagName).toBe("H1"));
    expect(document.activeElement?.textContent?.trim()).toBe("Settings");
    expect(pageHeaderBar().contains(document.activeElement)).toBe(true);
  });

  it("keeps exactly one h1, in the header bar, after a route change", async () => {
    const { router } = await mountAt("/keys");

    await router.push("/notifications");
    await flushPromises();

    await vi.waitFor(() => expect(textOf(pageHeaderBar().querySelector("h1"))).toBe("Notifications"));
    expect(document.querySelectorAll("h1")).toHaveLength(1);
  });

  it("moves focus to the new heading when the header's update link is followed", async () => {
    mocks.latest.mockResolvedValue(NEW_RELEASE);
    await mountAt("/keys");
    const updateLink = [...pageHeaderBar().querySelectorAll<HTMLAnchorElement>("a")].find(
      (link) => textOf(link) === "v1.9.0 available",
    );
    updateLink?.focus();

    updateLink?.click();

    await vi.waitFor(() => expect(textOf(document.activeElement)).toBe("What's new"));
    expect(document.activeElement?.tagName).toBe("H1");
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

  describe("sidebar toggle", () => {
    it("names the toggle and says the sidebar is expanded", async () => {
      await mountAt("/keys");

      expect(sidebarToggle().getAttribute("aria-expanded")).toBe("true");
      expect(sidebarToggle().getAttribute("aria-keyshortcuts")).toBe("Control+B Meta+B");
      expect(desktopSidebar().dataset.state).toBe("expanded");
    });

    it("collapses the sidebar to icons and remembers it", async () => {
      await mountAt("/keys");

      sidebarToggle().click();
      await flushPromises();

      expect(desktopSidebar().dataset.state).toBe("collapsed");
      expect(desktopSidebar().dataset.collapsible).toBe("icon");
      expect(sidebarToggle().getAttribute("aria-expanded")).toBe("false");
      expect(localStorage.getItem("sidebarOpen")).toBe("false");
    });

    it("stays collapsed after signing out and back in without a reload", async () => {
      const { wrapper } = await mountAt("/keys");
      sidebarToggle().click();
      await flushPromises();
      mounted.splice(mounted.indexOf(wrapper), 1);
      wrapper.unmount();

      await mountAt("/logs");

      expect(desktopSidebar().dataset.state).toBe("collapsed");
    });

    it("still collapses when storage is blocked, starting expanded", async () => {
      await mountAt("/keys", SCREEN_STUBS, { storageBlocked: true });
      expect(desktopSidebar().dataset.state).toBe("expanded");

      sidebarToggle().click();
      await flushPromises();

      expect(desktopSidebar().dataset.state).toBe("collapsed");
    });

    it("toggles with Ctrl+B", async () => {
      await mountAt("/keys");

      document.dispatchEvent(new KeyboardEvent("keydown", { key: "b", ctrlKey: true, bubbles: true }));
      await flushPromises();
      expect(desktopSidebar().dataset.state).toBe("collapsed");

      document.dispatchEvent(new KeyboardEvent("keydown", { key: "b", metaKey: true, bubbles: true }));
      await flushPromises();
      expect(desktopSidebar().dataset.state).toBe("expanded");
    });

    it.each([
      ["a page link", "nav[aria-label='Main'] a[href='/logs']"],
      ["the user button", "button[aria-haspopup='menu']"],
    ])("keeps focus on %s when Ctrl+B collapses and expands the sidebar", async (_name, selector) => {
      await mountAt("/keys");
      document.querySelector<HTMLElement>(selector)?.focus();

      document.activeElement?.dispatchEvent(new KeyboardEvent("keydown", { key: "b", ctrlKey: true, bubbles: true }));
      await flushPromises();
      expect(desktopSidebar().dataset.state).toBe("collapsed");
      expect(document.activeElement).toBe(document.querySelector(selector));

      document.activeElement?.dispatchEvent(new KeyboardEvent("keydown", { key: "b", ctrlKey: true, bubbles: true }));
      await flushPromises();
      expect(desktopSidebar().dataset.state).toBe("expanded");
      expect(document.activeElement).toBe(document.querySelector(selector));
    });

    it("ignores Ctrl+B typed into a field", async () => {
      await mountAt("/keys");
      const field = document.createElement("input");
      document.querySelector("main")?.append(field);
      field.focus();

      const press = new KeyboardEvent("keydown", { key: "b", ctrlKey: true, bubbles: true, cancelable: true });
      field.dispatchEvent(press);
      await flushPromises();

      expect(desktopSidebar().dataset.state).toBe("expanded");
      expect(press.defaultPrevented).toBe(false);
    });

    it.each(["textarea", "select"])("ignores Ctrl+B in a %s", async (tag) => {
      await mountAt("/keys");
      const field = document.createElement(tag);
      document.querySelector("main")?.append(field);

      field.dispatchEvent(new KeyboardEvent("keydown", { key: "b", ctrlKey: true, bubbles: true }));
      await flushPromises();

      expect(desktopSidebar().dataset.state).toBe("expanded");
    });

    it("ignores Ctrl+B in editable text", async () => {
      await mountAt("/keys");
      const editable = document.createElement("div");
      editable.contentEditable = "true";
      document.querySelector("main")?.append(editable);

      editable.dispatchEvent(new KeyboardEvent("keydown", { key: "b", metaKey: true, bubbles: true }));
      await flushPromises();

      expect(desktopSidebar().dataset.state).toBe("expanded");
    });

    it("ignores Ctrl+B while a dialog is open", async () => {
      localStorage.setItem("whatsNewSeenVersion", "1.8.1");
      await mountAt("/logs");
      expect(document.querySelector("[role='dialog']")).not.toBeNull();

      document.activeElement?.dispatchEvent(new KeyboardEvent("keydown", { key: "b", ctrlKey: true, bubbles: true }));
      await flushPromises();

      expect(desktopSidebar().dataset.state).toBe("expanded");
    });

    it("keeps every link's name when collapsed", async () => {
      const { wrapper } = await mountAt("/keys");

      sidebarToggle().click();
      await flushPromises();

      expect(wrapper.findAll("nav a").map((link) => link.text())).toEqual([
        "Overview",
        "API keys",
        "Logs",
        "Notifications",
        "Settings",
        "What's new",
      ]);
    });

    it("opens collapsed after a reload when it was collapsed", async () => {
      localStorage.setItem("sidebarOpen", "false");

      await mountAt("/keys");

      expect(desktopSidebar().dataset.state).toBe("collapsed");
      expect(sidebarToggle().getAttribute("aria-expanded")).toBe("false");
    });
  });

  describe("update indicators", () => {
    it("shows the new version in the header bar, linking to what's new", async () => {
      mocks.latest.mockResolvedValue(NEW_RELEASE);

      await mountAt("/keys");

      const link = [...pageHeaderBar().querySelectorAll("a")].find((candidate) => textOf(candidate) === "v1.9.0 available");
      expect(link?.getAttribute("href")).toBe("/whats-new");
    });

    it("shows nothing in the header bar when no release is known", async () => {
      await mountAt("/keys");

      expect(pageHeaderBar().querySelector("a")).toBeNull();
      expect(textOf(pageHeaderBar())).not.toContain("available");
    });

    it("never shows an update on a development build", async () => {
      mocks.getConfig.mockResolvedValue({ version: "dev" });
      mocks.latest.mockResolvedValue(NEW_RELEASE);

      await mountAt("/keys");

      expect(mocks.latest).not.toHaveBeenCalled();
      expect(document.body.textContent).not.toContain("available");
      expect(document.body.textContent).not.toContain("Update");
    });
  });

  describe("user menu", () => {
    it("signs out through the API and returns to login", async () => {
      mocks.logout.mockResolvedValue(undefined);
      const { router } = await mountAt("/keys");
      await openUserMenu();

      menuItem("Sign out").click();

      await vi.waitFor(() => expect(router.currentRoute.value.name).toBe("Login"));
      expect(mocks.logout).toHaveBeenCalledOnce();
      expect(useAuthStore().isAuthenticated).toBe(false);
    });

    it("keeps the user signed in and says so when sign out fails", async () => {
      mocks.logout.mockRejectedValue(new Error("offline"));
      const { router } = await mountAt("/keys");
      await openUserMenu();

      menuItem("Sign out").click();
      await flushPromises();
      await vi.waitFor(() => expect(document.body.textContent).toContain("Could not sign out. Try again."));

      expect(useAuthStore().isAuthenticated).toBe(true);
      expect(router.currentRoute.value.path).toBe("/keys");
    });
  });

  describe("on a phone", () => {
    it("hides the sidebar until the toggle opens it as a sheet", async () => {
      stubViewportWidth(true);
      await mountAt("/keys");

      expect(document.querySelector("[data-slot='sidebar'][data-state]")).toBeNull();
      expect(sidebarToggle().getAttribute("aria-expanded")).toBe("false");

      const sheet = await openSheet();

      expect(sidebarToggle().getAttribute("aria-expanded")).toBe("true");
      expect(sheet.querySelector("nav[aria-label='Main']")).not.toBeNull();
    });

    it("closes the sheet when the current page's link is chosen and focuses the heading", async () => {
      stubViewportWidth(true);
      await mountAt("/keys");
      const sheet = await openSheet();

      sheet.querySelector<HTMLElement>("a[href='/keys']")?.click();

      await vi.waitFor(() => expect(sheetIsOpen()).toBe(false));
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(document.activeElement?.tagName).toBe("H1");
      expect(textOf(document.activeElement)).toBe("API keys");
    });

    it("closes the sheet when another page is chosen and focuses that page's heading", async () => {
      stubViewportWidth(true);
      const { router } = await mountAt("/keys");
      const sheet = await openSheet();

      sheet.querySelector<HTMLElement>("a[href='/logs']")?.click();

      await vi.waitFor(() => expect(router.currentRoute.value.path).toBe("/logs"));
      await vi.waitFor(() => expect(sheetIsOpen()).toBe(false));
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(textOf(document.activeElement)).toBe("Logs");
      expect(document.activeElement?.tagName).toBe("H1");
    });

    it("closes the sheet when the window widens to the sidebar layout", async () => {
      const setNarrow = stubViewportWidth(true);
      await mountAt("/keys");
      await openSheet();

      setNarrow(false);

      await vi.waitFor(() => expect(sheetIsOpen()).toBe(false));
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(document.activeElement?.tagName).toBe("H1");
      expect(desktopSidebar().dataset.state).toBe("expanded");
    });

    it("closes the sheet when the browser goes back to another page", async () => {
      stubViewportWidth(true);
      const { router } = await mountAt("/keys");
      await openSheet();

      await router.push("/logs");
      await flushPromises();

      await vi.waitFor(() => expect(sheetIsOpen()).toBe(false));
      expect(textOf(pageHeaderBar().querySelector("h1"))).toBe("Logs");
    });

    it("returns focus to the toggle when the sheet is closed with Escape", async () => {
      stubViewportWidth(true);
      await mountAt("/keys");
      sidebarToggle().focus();
      await openSheet();

      document.activeElement?.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));

      await vi.waitFor(() => expect(sheetIsOpen()).toBe(false));
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(document.activeElement).toBe(sidebarToggle());
    });

    it("does not reopen the sheet when the window narrows again", async () => {
      const setNarrow = stubViewportWidth(true);
      await mountAt("/keys");
      await openSheet();
      setNarrow(false);
      await vi.waitFor(() => expect(sheetIsOpen()).toBe(false));

      setNarrow(true);
      await flushPromises();

      expect(sheetIsOpen()).toBe(false);
    });
  });
});
