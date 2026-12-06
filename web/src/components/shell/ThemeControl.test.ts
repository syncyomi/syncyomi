import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { defineComponent, h } from "vue";
import ThemeControl from "./ThemeControl.vue";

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

const mountControl = () => {
  const pinia = createPinia();
  setActivePinia(pinia);
  return mount(ThemeControl, { global: { plugins: [pinia] } });
};

const blockedStorage = {
  getItem: () => {
    throw new DOMException("Storage is blocked", "SecurityError");
  },
  setItem: () => {
    throw new DOMException("Storage is blocked", "SecurityError");
  },
};

const htmlIsDark = () => document.documentElement.classList.contains("dark");

describe("ThemeControl", () => {
  beforeEach(() => {
    localStorage.clear();
    document.documentElement.classList.remove("dark");
    stubSystemScheme(false);
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("defaults to dark when nothing is stored", () => {
    const wrapper = mountControl();

    expect(htmlIsDark()).toBe(true);
    expect(wrapper.get<HTMLInputElement>("input[value=dark]").element.checked).toBe(true);
  });

  it("applies a stored light theme", () => {
    localStorage.setItem("theme", "light");

    const wrapper = mountControl();

    expect(htmlIsDark()).toBe(false);
    expect(wrapper.get<HTMLInputElement>("input[value=light]").element.checked).toBe(true);
  });

  it("applies a stored dark theme", () => {
    localStorage.setItem("theme", "dark");

    mountControl();

    expect(htmlIsDark()).toBe(true);
  });

  it("follows a dark system scheme when system is stored", () => {
    localStorage.setItem("theme", "system");
    stubSystemScheme(true);

    const wrapper = mountControl();

    expect(htmlIsDark()).toBe(true);
    expect(wrapper.get<HTMLInputElement>("input[value=system]").element.checked).toBe(true);
  });

  it("follows a light system scheme when system is stored", () => {
    localStorage.setItem("theme", "system");

    mountControl();

    expect(htmlIsDark()).toBe(false);
  });

  it("falls back to dark for an unknown stored value", () => {
    localStorage.setItem("theme", "sepia");

    mountControl();

    expect(htmlIsDark()).toBe(true);
  });

  it("persists and applies the chosen theme", async () => {
    const wrapper = mountControl();

    await wrapper.get("input[value=light]").setValue(true);

    expect(localStorage.getItem("theme")).toBe("light");
    expect(htmlIsDark()).toBe(false);
  });

  it("keeps each control's choice when two are on the page", async () => {
    const pinia = createPinia();
    setActivePinia(pinia);
    const TwoControls = defineComponent({
      render: () => [h(ThemeControl), h(ThemeControl)],
    });
    const wrapper = mount(TwoControls, {
      attachTo: document.body,
      global: { plugins: [pinia] },
    });
    const [first, second] = wrapper.findAllComponents(ThemeControl);
    if (!first || !second) throw new Error("Both controls must render");

    await second.get("input[value=light]").setValue(true);

    expect(first.get<HTMLInputElement>("input[value=light]").element.checked).toBe(true);
    expect(second.get<HTMLInputElement>("input[value=light]").element.checked).toBe(true);
    wrapper.unmount();
  });

  it("falls back to dark when storage cannot be read", () => {
    vi.stubGlobal("localStorage", blockedStorage);

    const wrapper = mountControl();

    expect(htmlIsDark()).toBe(true);
    expect(wrapper.get<HTMLInputElement>("input[value=dark]").element.checked).toBe(true);
  });

  it("still applies a choice when storage cannot be written", async () => {
    vi.stubGlobal("localStorage", blockedStorage);
    const wrapper = mountControl();

    await wrapper.get("input[value=light]").setValue(true);

    expect(htmlIsDark()).toBe(false);
    expect(wrapper.get<HTMLInputElement>("input[value=light]").element.checked).toBe(true);
  });

  it("names the group and each option", () => {
    const wrapper = mountControl();

    expect(wrapper.get("fieldset legend").text()).toBe("Theme");
    const labels = wrapper.findAll("label").map((label) => label.text());
    expect(labels).toEqual(["Light", "Dark", "System"]);
  });
});
