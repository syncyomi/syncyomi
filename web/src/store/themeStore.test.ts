import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { flushPromises } from "@vue/test-utils";
import { nextTick } from "vue";

const { api } = vi.hoisted(() => ({ api: { get: vi.fn(), update: vi.fn() } }));

vi.mock("@/api/APIClient", () => ({
  APIClient: { preferences: { get: api.get, update: api.update } },
}));

import { COLOR_THEMES, useThemeStore } from "./themeStore";

const blockedStorage = {
  getItem: () => {
    throw new DOMException("Storage is blocked", "SecurityError");
  },
  setItem: () => {
    throw new DOMException("Storage is blocked", "SecurityError");
  },
  clear: () => {},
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

const html = document.documentElement;
const htmlIsDark = () => html.classList.contains("dark");

const startStore = () => {
  setActivePinia(createPinia());
  return useThemeStore();
};

const account = (color_theme: string, mode: string): AccountPreferences => ({ color_theme, mode });

const storeLinkedTo = async (preferences: AccountPreferences) => {
  api.get.mockResolvedValue(preferences);
  const store = startStore();
  await store.linkAccount();
  await flushPromises();
  return store;
};

describe("themeStore", () => {
  beforeEach(() => {
    localStorage.clear();
    html.classList.remove("dark");
    delete html.dataset.theme;
    stubSystemScheme(false);
    api.get.mockReset();
    api.update.mockReset();
    api.update.mockImplementation(async (fields: Partial<AccountPreferences>) => ({ ...account("", ""), ...fields }));
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  describe("mode", () => {
    it("defaults to dark", () => {
      const store = startStore();

      expect(store.preference).toBe("dark");
      expect(htmlIsDark()).toBe(true);
    });

    it("applies a stored light mode", () => {
      localStorage.setItem("theme", "light");

      const store = startStore();

      expect(store.resolved).toBe("light");
      expect(htmlIsDark()).toBe(false);
    });

    it("follows the system scheme when system is chosen", () => {
      localStorage.setItem("theme", "system");
      stubSystemScheme(true);

      const store = startStore();

      expect(store.resolved).toBe("dark");
      expect(htmlIsDark()).toBe(true);
    });

    it("follows a light system scheme", () => {
      localStorage.setItem("theme", "system");

      const store = startStore();

      expect(store.resolved).toBe("light");
      expect(htmlIsDark()).toBe(false);
    });

    it("stores and applies a chosen mode", async () => {
      const store = startStore();

      store.setPreference("light");
      await nextTick();

      expect(localStorage.getItem("theme")).toBe("light");
      expect(htmlIsDark()).toBe(false);
    });
  });

  describe("colour theme", () => {
    it("lists the six themes in order", () => {
      expect(COLOR_THEMES.map((theme) => [theme.id, theme.name])).toEqual([
        ["syncyomi", "SyncYomi"],
        ["sakura", "Sakura"],
        ["matcha", "Matcha"],
        ["ember", "Ember"],
        ["tide", "Tide"],
        ["dusk", "Dusk"],
      ]);
    });

    it("defaults to SyncYomi with no theme attribute", () => {
      const store = startStore();

      expect(store.colorTheme).toBe("syncyomi");
      expect(html.hasAttribute("data-theme")).toBe(false);
    });

    it("applies and stores a chosen theme", async () => {
      const store = startStore();

      store.setColorTheme("sakura");
      await nextTick();

      expect(html.dataset.theme).toBe("sakura");
      expect(localStorage.getItem("color-theme")).toBe("sakura");
    });

    it("applies a stored theme on start", () => {
      localStorage.setItem("color-theme", "tide");

      const store = startStore();

      expect(store.colorTheme).toBe("tide");
      expect(html.dataset.theme).toBe("tide");
    });

    it("falls back to SyncYomi for an unknown stored theme", () => {
      localStorage.setItem("color-theme", "sepia");

      const store = startStore();

      expect(store.colorTheme).toBe("syncyomi");
      expect(html.hasAttribute("data-theme")).toBe(false);
    });

    it("removes the attribute when switching back to SyncYomi", async () => {
      localStorage.setItem("color-theme", "dusk");
      const store = startStore();

      store.setColorTheme("syncyomi");
      await nextTick();

      expect(html.hasAttribute("data-theme")).toBe(false);
      expect(localStorage.getItem("color-theme")).toBe("syncyomi");
    });

    it("keeps the theme apart from the mode", async () => {
      const store = startStore();

      store.setColorTheme("matcha");
      store.setPreference("light");
      await nextTick();

      expect(html.dataset.theme).toBe("matcha");
      expect(htmlIsDark()).toBe(false);
    });

    it("still applies a choice for the page when storage is blocked", async () => {
      vi.stubGlobal("localStorage", blockedStorage);
      const store = startStore();
      expect(store.colorTheme).toBe("syncyomi");

      store.setColorTheme("ember");
      await nextTick();

      expect(store.colorTheme).toBe("ember");
      expect(html.dataset.theme).toBe("ember");
    });
  });
  describe("account", () => {
    it("takes the account's theme and mode over this browser's", async () => {
      localStorage.setItem("color-theme", "sakura");
      localStorage.setItem("theme", "dark");

      const store = await storeLinkedTo(account("tide", "light"));

      expect([store.colorTheme, store.preference]).toEqual(["tide", "light"]);
      expect(html.dataset.theme).toBe("tide");
      expect(htmlIsDark()).toBe(false);
      expect([localStorage.getItem("color-theme"), localStorage.getItem("theme")]).toEqual(["tide", "light"]);
      expect(api.update).not.toHaveBeenCalled();
    });

    it("seeds an account that has no choice yet from this browser, in one request", async () => {
      localStorage.setItem("color-theme", "sakura");
      localStorage.setItem("theme", "dark");

      const store = await storeLinkedTo(account("", ""));

      expect(api.update).toHaveBeenCalledTimes(1);
      expect(api.update).toHaveBeenCalledWith({ color_theme: "sakura", mode: "dark" });
      expect([store.colorTheme, store.preference]).toEqual(["sakura", "dark"]);
      expect(html.dataset.theme).toBe("sakura");
      expect([localStorage.getItem("color-theme"), localStorage.getItem("theme")]).toEqual(["sakura", "dark"]);
    });

    it("seeds only the field the account lacks", async () => {
      localStorage.setItem("color-theme", "sakura");
      localStorage.setItem("theme", "light");

      const store = await storeLinkedTo(account("ember", ""));

      expect(store.colorTheme).toBe("ember");
      expect(api.update).toHaveBeenCalledTimes(1);
      expect(api.update).toHaveBeenCalledWith({ mode: "light" });
    });

    it("seeds nothing this browser never chose", async () => {
      await storeLinkedTo(account("", ""));

      expect(api.update).not.toHaveBeenCalled();
    });

    it("keeps this browser's theme when the account has one this build does not know", async () => {
      localStorage.setItem("color-theme", "matcha");

      const store = await storeLinkedTo(account("aurora", "light"));

      expect(store.colorTheme).toBe("matcha");
      expect(html.dataset.theme).toBe("matcha");
      expect(store.preference).toBe("light");
      expect(api.update).not.toHaveBeenCalled();
    });

    it("keeps this browser's choice when the account cannot be read", async () => {
      localStorage.setItem("color-theme", "dusk");
      api.get.mockRejectedValue(new Error("offline"));
      const store = startStore();

      await expect(store.linkAccount()).resolves.toBeUndefined();
      await flushPromises();

      expect(store.colorTheme).toBe("dusk");
      expect(html.dataset.theme).toBe("dusk");
      expect(api.update).not.toHaveBeenCalled();
    });

    it("reads the account once however often it is linked", async () => {
      const store = await storeLinkedTo(account("tide", "light"));

      await store.linkAccount();

      expect(api.get).toHaveBeenCalledTimes(1);
    });

    it("makes no request until an account is linked", async () => {
      const store = startStore();

      store.setColorTheme("sakura");
      store.setPreference("light");
      await flushPromises();

      expect(api.get).not.toHaveBeenCalled();
      expect(api.update).not.toHaveBeenCalled();
    });

    it("saves only the changed field and applies it before the server answers", async () => {
      const store = await storeLinkedTo(account("tide", "light"));
      api.update.mockReturnValue(new Promise(() => {}));

      store.setColorTheme("ember");
      await nextTick();
      expect(html.dataset.theme).toBe("ember");
      expect(api.update).toHaveBeenLastCalledWith({ color_theme: "ember" });

      store.setPreference("dark");
      await nextTick();
      expect(htmlIsDark()).toBe(true);
      expect(api.update).toHaveBeenLastCalledWith({ mode: "dark" });
      expect(api.update).toHaveBeenCalledTimes(2);
    });

    it("keeps a later choice when an earlier save answers", async () => {
      const store = await storeLinkedTo(account("tide", "light"));
      const first = Promise.withResolvers<AccountPreferences>();
      const second = Promise.withResolvers<AccountPreferences>();
      api.update.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);

      store.setColorTheme("sakura");
      store.setColorTheme("dusk");
      first.resolve(account("sakura", "light"));
      await flushPromises();

      expect(store.colorTheme).toBe("dusk");
      expect(html.dataset.theme).toBe("dusk");
      second.resolve(account("dusk", "light"));
      await flushPromises();
      expect(store.colorTheme).toBe("dusk");
    });

    it("keeps a choice made while the account loads", async () => {
      const loading = Promise.withResolvers<AccountPreferences>();
      api.get.mockReturnValue(loading.promise);
      const store = startStore();
      const linking = store.linkAccount();

      store.setColorTheme("matcha");
      loading.resolve(account("tide", "light"));
      await linking;
      await flushPromises();

      expect(store.colorTheme).toBe("matcha");
      expect(localStorage.getItem("color-theme")).toBe("matcha");
      expect(store.preference).toBe("light");
      expect(api.update).toHaveBeenCalledTimes(1);
      expect(api.update).toHaveBeenCalledWith({ color_theme: "matcha" });
    });

    it("keeps a choice that could not be saved", async () => {
      const store = await storeLinkedTo(account("tide", "light"));
      api.update.mockRejectedValue(new Error("offline"));

      store.setColorTheme("ember");
      await flushPromises();

      expect(store.colorTheme).toBe("ember");
      expect(html.dataset.theme).toBe("ember");
      expect(localStorage.getItem("color-theme")).toBe("ember");
      expect(api.update).toHaveBeenCalledTimes(1);
    });

    it("stops saving and keeps the look once unlinked", async () => {
      const store = await storeLinkedTo(account("tide", "light"));

      store.unlinkAccount();
      store.setColorTheme("ember");
      await flushPromises();

      expect(api.update).not.toHaveBeenCalled();
      expect(html.dataset.theme).toBe("ember");
    });

    it("reads the account again after it is linked anew", async () => {
      const store = await storeLinkedTo(account("tide", "light"));

      store.unlinkAccount();
      await store.linkAccount();

      expect(api.get).toHaveBeenCalledTimes(2);
    });
  });
});
