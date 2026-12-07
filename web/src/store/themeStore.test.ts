import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { nextTick } from "vue";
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

describe("themeStore", () => {
  beforeEach(() => {
    localStorage.clear();
    html.classList.remove("dark");
    delete html.dataset.theme;
    stubSystemScheme(false);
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
});
