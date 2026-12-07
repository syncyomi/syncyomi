import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia, setActivePinia } from "pinia";
import { bodyText, mountWithProviders } from "@/test/mountWithProviders";

const { api } = vi.hoisted(() => ({ api: { get: vi.fn(), update: vi.fn() } }));

vi.mock("@/api/APIClient", () => ({
  APIClient: { preferences: { get: api.get, update: api.update } },
}));

import { COLOR_THEMES, useThemeStore } from "@/store/themeStore";
import AppearanceSettings from "./AppearanceSettings.vue";

const SAVE_FAILED = "Could not save your theme. It will stay in this browser.";

const html = document.documentElement;
const mounted: { unmount: () => void }[] = [];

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

const mountCard = async ({ linked = false } = {}) => {
  const pinia = createPinia();
  setActivePinia(pinia);
  const { wrapper } = mountWithProviders(AppearanceSettings, {}, new QueryClient(), pinia);
  mounted.push(wrapper);
  if (linked) await useThemeStore().linkAccount();
  await flushPromises();
};

const occurrences = (text: string): number => bodyText().split(text).length - 1;

const textOf = (element: Element | null | undefined): string => (element?.textContent ?? "").replace(/\s+/g, " ").trim();

const nameOf = (element: Element): string => {
  const labelledBy = element.getAttribute("aria-labelledby");
  if (labelledBy) return labelledBy.split(" ").map((id) => textOf(document.getElementById(id))).join(" ");
  return element.getAttribute("aria-label") ?? textOf(element);
};

const press = (target: Element | null, key: string) => {
  target?.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
};

const themeGroup = (): HTMLElement => {
  const group = document.querySelector<HTMLElement>("[role='radiogroup']");
  if (!group) throw new Error("No theme radio group");
  return group;
};

const themeRadios = () => [...themeGroup().querySelectorAll<HTMLElement>("[role='radio']")];

const themeRadio = (name: string): HTMLElement => {
  const radio = themeRadios().find((candidate) => nameOf(candidate) === name);
  if (!radio) throw new Error(`No theme ${name}`);
  return radio;
};

const checkedTheme = (): string =>
  themeRadios()
    .filter((radio) => radio.getAttribute("aria-checked") === "true")
    .map(nameOf)
    .join(", ");

const modeGroup = (): HTMLElement => {
  const group = document.querySelector<HTMLElement>("[data-slot='toggle-group']");
  if (!group) throw new Error("No mode group");
  return group;
};

const modeButton = (name: string): HTMLButtonElement => {
  const button = [...modeGroup().querySelectorAll<HTMLButtonElement>("button")].find(
    (candidate) => textOf(candidate) === name,
  );
  if (!button) throw new Error(`No mode ${name}`);
  return button;
};

const pressedModes = (): string[] =>
  [...modeGroup().querySelectorAll("button")]
    .filter((button) => button.getAttribute("aria-pressed") === "true")
    .map((button) => textOf(button));

describe("AppearanceSettings", () => {
  beforeEach(() => {
    localStorage.clear();
    html.classList.remove("dark");
    delete html.dataset.theme;
    stubSystemScheme(false);
    api.get.mockReset();
    api.update.mockReset();
    api.get.mockResolvedValue({ color_theme: "", mode: "" });
    api.update.mockResolvedValue({ color_theme: "", mode: "" });
  });

  afterEach(() => {
    mounted.splice(0).forEach((wrapper) => wrapper.unmount());
    document.body.replaceChildren();
    vi.restoreAllMocks();
  });

  it("is a card named Appearance that says where the choice is kept", async () => {
    await mountCard();

    const section = document.querySelector("section");
    expect(textOf(document.getElementById(section?.getAttribute("aria-labelledby") ?? ""))).toBe("Appearance");
    expect(textOf(section)).toContain("Saved to your account.");
  });

  describe("theme", () => {
    it("offers the six themes in order with the stored one checked", async () => {
      localStorage.setItem("color-theme", "tide");

      await mountCard();

      expect(nameOf(themeGroup())).toBe("Theme");
      expect(themeRadios().map(nameOf)).toEqual(["SyncYomi", "Sakura", "Matcha", "Ember", "Tide", "Dusk"]);
      expect(checkedTheme()).toBe("Tide");
    });

    it("checks SyncYomi when nothing is stored", async () => {
      await mountCard();

      expect(checkedTheme()).toBe("SyncYomi");
    });

    it("applies a theme as soon as it is chosen", async () => {
      await mountCard();

      themeRadio("Matcha").click();
      await flushPromises();

      expect(checkedTheme()).toBe("Matcha");
      expect(html.dataset.theme).toBe("matcha");
      expect(localStorage.getItem("color-theme")).toBe("matcha");
    });

    it("enters on the checked theme and moves the choice with the arrow keys", async () => {
      localStorage.setItem("color-theme", "ember");
      await mountCard();

      themeGroup().focus();
      await flushPromises();
      expect(document.activeElement).toBe(themeRadio("Ember"));

      press(document.activeElement, "ArrowRight");
      await flushPromises();

      expect(document.activeElement).toBe(themeRadio("Tide"));
      expect(checkedTheme()).toBe("Tide");
      expect(html.dataset.theme).toBe("tide");
      expect(themeRadios().filter((radio) => radio.tabIndex === 0).map(nameOf)).toEqual(["Tide"]);
    });

    it("names each theme in its own heading font", async () => {
      await mountCard();

      const fonts = themeRadios().map((radio) => {
        const name = document.getElementById(radio.getAttribute("aria-labelledby") ?? "");
        return name?.style.fontFamily ?? "";
      });
      expect(fonts.map((font) => font.split(",")[0]?.replaceAll('"', ""))).toEqual([
        "Inter Variable",
        "Nunito Variable",
        "DM Sans Variable",
        "Fraunces Variable",
        "Geist Variable",
        "Space Grotesk Variable",
      ]);
    });

    it("draws each preview with its theme's corners and surface", async () => {
      await mountCard();

      const previews = [...themeGroup().querySelectorAll<HTMLElement>("[data-theme-preview]")];
      expect(previews.map((preview) => preview.style.borderRadius)).toEqual(
        COLOR_THEMES.map((theme) => theme.style.radius),
      );
      const surfaces = previews.map((preview) => preview.querySelector<HTMLElement>("[data-preview-card]"));
      expect(surfaces.map((surface) => surface?.style.boxShadow)).toEqual(
        COLOR_THEMES.map((theme) => theme.style.shadowSm),
      );
    });

    it("hides the previews from assistive technology", async () => {
      await mountCard();

      const previews = themeGroup().querySelectorAll("[data-theme-preview]");
      expect(previews).toHaveLength(6);
      previews.forEach((preview) => expect(preview.closest("[aria-hidden='true']")).not.toBeNull());
    });
  });

  describe("saving to the account", () => {
    it("keeps a choice it could not save and says so once", async () => {
      api.update.mockRejectedValue(new Error("offline"));
      await mountCard({ linked: true });

      themeRadio("Matcha").click();
      await flushPromises();

      expect(checkedTheme()).toBe("Matcha");
      expect(html.dataset.theme).toBe("matcha");
      await vi.waitFor(() => expect(occurrences(SAVE_FAILED)).toBe(1));
    });

    it("stays quiet when the account cannot be read", async () => {
      localStorage.setItem("color-theme", "dusk");
      api.get.mockRejectedValue(new Error("offline"));

      await mountCard({ linked: true });
      await new Promise((resolve) => setTimeout(resolve, 50));

      expect(checkedTheme()).toBe("Dusk");
      expect(occurrences(SAVE_FAILED)).toBe(0);
      expect(document.querySelector("[data-sonner-toast]")).toBeNull();
    });
  });

  describe("mode", () => {
    it("shows the stored mode as pressed", async () => {
      localStorage.setItem("theme", "system");

      await mountCard();

      expect(nameOf(modeGroup())).toBe("Mode");
      expect([...modeGroup().querySelectorAll("button")].map((button) => textOf(button))).toEqual([
        "Light",
        "Dark",
        "System",
      ]);
      expect(pressedModes()).toEqual(["System"]);
    });

    it("switches to light mode", async () => {
      await mountCard();
      expect(html.classList.contains("dark")).toBe(true);

      modeButton("Light").click();
      await flushPromises();

      expect(html.classList.contains("dark")).toBe(false);
      expect(pressedModes()).toEqual(["Light"]);
    });

    it("cannot be left without a mode", async () => {
      await mountCard();

      modeButton("Dark").click();
      await flushPromises();

      expect(pressedModes()).toEqual(["Dark"]);
      expect(html.classList.contains("dark")).toBe(true);
    });
  });
});
