import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia, setActivePinia } from "pinia";
import { defineComponent, h } from "vue";
import { mountWithProviders } from "@/test/mountWithProviders";
import { createTestRouter } from "@/test/testRouter";
import { SidebarProvider, useSidebar } from "@/components/ui/sidebar";
import { useAuthStore } from "@/store/auth/authStore";

const { api } = vi.hoisted(() => ({ api: { logout: vi.fn() } }));

vi.mock("@/api/APIClient", () => ({
  APIClient: { auth: { logout: api.logout } },
}));

import NavUser from "./NavUser.vue";

const SidebarToggle = () => h("button", { "data-test": "toggle-sidebar", onClick: useSidebar().toggleSidebar });

const InProvider = defineComponent({
  props: { open: { type: Boolean, default: true } },
  setup: (props) => () =>
    h(SidebarProvider, { defaultOpen: props.open }, () => [h(NavUser), h(SidebarToggle)]),
});

const mountedMenus: { unmount: () => void }[] = [];

const mountMenu = async (path = "/keys", { blockStorage = false, username = "kaiser", open = true } = {}) => {
  const pinia = createPinia();
  setActivePinia(pinia);
  useAuthStore().login(username);
  if (blockStorage) vi.stubGlobal("localStorage", blockedStorage);
  const router = await createTestRouter(path);
  const mounted = mountWithProviders(InProvider, { open }, new QueryClient(), pinia, [router]);
  mountedMenus.push(mounted.wrapper);
  await flushPromises();
  return { ...mounted, router };
};

const stubSystemScheme = (prefersDark: boolean) => {
  vi.spyOn(window, "matchMedia").mockImplementation(
    (query: string) =>
      ({
        matches: query === "(prefers-color-scheme: dark)" && prefersDark,
        media: query,
        addEventListener: () => {},
        removeEventListener: () => {},
      }) as unknown as MediaQueryList,
  );
};

const blockedStorage = {
  getItem: () => {
    throw new DOMException("Storage is blocked", "SecurityError");
  },
  setItem: () => {
    throw new DOMException("Storage is blocked", "SecurityError");
  },
  clear: () => {},
};

const htmlIsDark = () => document.documentElement.classList.contains("dark");

const textOf = (element: Element | null | undefined): string => (element?.textContent ?? "").replace(/\s+/g, " ").trim();

const spokenText = (element: Element): string => {
  const copy = element.cloneNode(true);
  if (!(copy instanceof Element)) return "";
  copy.querySelectorAll("[aria-hidden='true']").forEach((hidden) => hidden.remove());
  return textOf(copy);
};

const trigger = (): HTMLButtonElement => {
  const button = document.querySelector<HTMLButtonElement>("button[aria-haspopup='menu']");
  if (!button) throw new Error("No user menu button");
  return button;
};

const press = (target: Element | null, key: string) => {
  target?.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
};

const openMenu = async (): Promise<HTMLElement> => {
  press(trigger(), "Enter");
  await flushPromises();
  const menu = document.querySelector<HTMLElement>("[role='menu']");
  if (!menu) throw new Error("The user menu did not open");
  return menu;
};

const themeItems = () => [...document.querySelectorAll<HTMLElement>("[role='menuitemradio']")];

const themeItem = (name: string): HTMLElement => {
  const item = themeItems().find((candidate) => textOf(candidate) === name);
  if (!item) throw new Error(`No theme item ${name}`);
  return item;
};

const checkedTheme = (): string => textOf(themeItems().find((item) => item.getAttribute("aria-checked") === "true"));

const openColorThemes = async (): Promise<HTMLElement> => {
  const subTrigger = [...document.querySelectorAll<HTMLElement>("[role='menuitem'][aria-haspopup='menu']")].find(
    (item) => textOf(item) === "Theme",
  );
  if (!subTrigger) throw new Error("No Theme submenu");
  subTrigger.focus();
  press(subTrigger, "ArrowRight");
  await flushPromises();
  const submenu = document.querySelector<HTMLElement>("[data-slot='dropdown-menu-sub-content']");
  if (!submenu) throw new Error("The Theme submenu did not open");
  return submenu;
};

const colorThemeItems = (submenu: HTMLElement) => [...submenu.querySelectorAll<HTMLElement>("[role='menuitemradio']")];

describe("NavUser", () => {
  beforeEach(() => {
    localStorage.clear();
    document.body.replaceChildren();
    document.documentElement.classList.remove("dark");
    delete document.documentElement.dataset.theme;
    api.logout.mockReset();
    stubSystemScheme(false);
  });

  afterEach(() => {
    mountedMenus.splice(0).forEach((menu) => menu.unmount());
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("shows the signed-in user on a button that opens a menu", async () => {
    await mountMenu();

    expect(spokenText(trigger())).toBe("kaiser Signed in");
    expect(trigger().getAttribute("aria-haspopup")).toBe("menu");
    expect(trigger().getAttribute("aria-expanded")).toBe("false");
  });

  it("names the button as the account when there is no username", async () => {
    await mountMenu("/keys", { username: "" });

    expect(trigger().getAttribute("aria-label")).toBe("Account, signed in");
    expect(trigger().querySelector("[data-slot='avatar-fallback'] svg")).not.toBeNull();
  });

  it("truncates a long username instead of widening the sidebar", async () => {
    await mountMenu("/keys", { username: "a-very-long-username-that-does-not-fit-in-the-sidebar" });

    const name = [...trigger().querySelectorAll("span")].find(
      (span) => span.textContent === "a-very-long-username-that-does-not-fit-in-the-sidebar",
    );
    expect(name?.classList.contains("truncate")).toBe(true);
    expect(name?.parentElement?.classList.contains("min-w-0")).toBe(true);
  });

  it("shows the username as a tooltip when the sidebar is collapsed", async () => {
    await mountMenu("/keys", { open: false });

    trigger().focus();
    await flushPromises();

    await vi.waitFor(() => expect(textOf(document.querySelector("[role='tooltip']"))).toBe("kaiser"));
  });

  it("keeps the same menu button when the sidebar collapses, so the menu still opens beside it", async () => {
    await mountMenu();
    const expandedButton = trigger();

    document.querySelector<HTMLButtonElement>("[data-test='toggle-sidebar']")?.click();
    await flushPromises();

    expect(trigger()).toBe(expandedButton);
    trigger().focus();
    await vi.waitFor(() => expect(textOf(document.querySelector("[role='tooltip']"))).toBe("kaiser"));
  });

  it("has no tooltip while the sidebar is expanded", async () => {
    await mountMenu();

    trigger().focus();
    await flushPromises();
    await new Promise((resolve) => setTimeout(resolve, 50));

    expect(document.querySelector("[role='tooltip']")).toBeNull();
  });

  it("holds the user, the theme choices and sign out", async () => {
    await mountMenu();

    const menu = await openMenu();

    expect(trigger().getAttribute("aria-expanded")).toBe("true");
    expect(textOf(menu.querySelector("[data-slot='dropdown-menu-label']"))).toContain("kaiser");
    const group = menu.querySelector<HTMLElement>("[role='group']");
    expect(textOf(document.getElementById(group?.getAttribute("aria-labelledby") ?? ""))).toBe("Mode");
    expect(themeItems().map((item) => textOf(item))).toEqual(["Light", "Dark", "System"]);
    expect([...menu.querySelectorAll("[role='menuitem']")].map((item) => textOf(item))).toEqual(["Theme", "Sign out"]);
  });

  describe("keyboard", () => {
    it("moves between items with the arrow keys", async () => {
      await mountMenu();
      await openMenu();
      const first = themeItem("Light");
      first.focus();

      press(document.activeElement, "ArrowDown");
      await flushPromises();

      expect(textOf(document.activeElement)).toBe("Dark");
    });

    it("closes on Escape and returns focus to the user button", async () => {
      await mountMenu();
      trigger().focus();
      await openMenu();

      press(document.activeElement, "Escape");
      await flushPromises();
      await new Promise((resolve) => setTimeout(resolve, 0));

      expect(document.querySelector("[role='menu']")).toBeNull();
      expect(document.activeElement).toBe(trigger());
    });
  });

  describe("colour theme", () => {
    it("lists the six themes with the stored one checked", async () => {
      localStorage.setItem("color-theme", "dusk");
      await mountMenu();
      await openMenu();

      const submenu = await openColorThemes();

      expect(colorThemeItems(submenu).map((item) => spokenText(item))).toEqual([
        "SyncYomi",
        "Sakura",
        "Matcha",
        "Ember",
        "Tide",
        "Dusk",
      ]);
      const checked = colorThemeItems(submenu).filter((item) => item.getAttribute("aria-checked") === "true");
      expect(checked.map((item) => spokenText(item))).toEqual(["Dusk"]);
    });

    it("shows each theme's colour beside its name", async () => {
      await mountMenu();
      await openMenu();

      const submenu = await openColorThemes();

      colorThemeItems(submenu).forEach((item) =>
        expect(item.querySelector("[aria-hidden='true'][data-theme-dot]")).not.toBeNull(),
      );
    });

    it("applies and stores the chosen theme", async () => {
      await mountMenu();
      await openMenu();
      const submenu = await openColorThemes();

      colorThemeItems(submenu)
        .find((item) => spokenText(item) === "Sakura")
        ?.click();
      await flushPromises();

      expect(document.documentElement.dataset.theme).toBe("sakura");
      expect(localStorage.getItem("color-theme")).toBe("sakura");
    });
  });

  describe("theme", () => {
    it("defaults to dark when nothing is stored", async () => {
      await mountMenu();
      await openMenu();

      expect(htmlIsDark()).toBe(true);
      expect(checkedTheme()).toBe("Dark");
    });

    it("applies a stored light theme", async () => {
      localStorage.setItem("theme", "light");

      await mountMenu();
      await openMenu();

      expect(htmlIsDark()).toBe(false);
      expect(checkedTheme()).toBe("Light");
    });

    it("follows a dark system scheme when system is stored", async () => {
      localStorage.setItem("theme", "system");
      stubSystemScheme(true);

      await mountMenu();
      await openMenu();

      expect(htmlIsDark()).toBe(true);
      expect(checkedTheme()).toBe("System");
    });

    it("follows a light system scheme when system is stored", async () => {
      localStorage.setItem("theme", "system");

      await mountMenu();

      expect(htmlIsDark()).toBe(false);
    });

    it("falls back to dark for an unknown stored value", async () => {
      localStorage.setItem("theme", "sepia");

      await mountMenu();
      await openMenu();

      expect(htmlIsDark()).toBe(true);
      expect(checkedTheme()).toBe("Dark");
    });

    it("persists and applies the chosen theme", async () => {
      await mountMenu();
      await openMenu();

      themeItem("Light").click();
      await flushPromises();

      expect(localStorage.getItem("theme")).toBe("light");
      expect(htmlIsDark()).toBe(false);
      await openMenu();
      expect(checkedTheme()).toBe("Light");
    });

    it("falls back to dark when storage cannot be read", async () => {
      await mountMenu("/keys", { blockStorage: true });
      await openMenu();

      expect(htmlIsDark()).toBe(true);
      expect(checkedTheme()).toBe("Dark");
    });

    it("still applies a choice when storage cannot be written", async () => {
      await mountMenu("/keys", { blockStorage: true });
      await openMenu();

      themeItem("Light").click();
      await flushPromises();

      expect(htmlIsDark()).toBe(false);
      await openMenu();
      expect(checkedTheme()).toBe("Light");
    });
  });
});
