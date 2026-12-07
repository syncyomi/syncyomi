import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createTestRouter } from "@/test/testRouter";
import { useAuthStore } from "@/store/auth/authStore";
import { useThemeStore } from "@/store/themeStore";

const { api } = vi.hoisted(() => ({ api: { get: vi.fn(), update: vi.fn() } }));

vi.mock("@/api/APIClient", () => ({
  APIClient: { preferences: { get: api.get, update: api.update } },
}));

import App from "./App.vue";

const mounted: { unmount: () => void }[] = [];

const mountApp = async ({ signedIn }: { signedIn: boolean }) => {
  const pinia = createPinia();
  setActivePinia(pinia);
  if (signedIn) useAuthStore().login("kaiser");
  const router = await createTestRouter(signedIn ? "/overview" : "/login");
  const wrapper = mount(App, { attachTo: document.body, global: { plugins: [pinia, router] } });
  mounted.push(wrapper);
  await flushPromises();
};

describe("App", () => {
  beforeEach(() => {
    localStorage.clear();
    document.documentElement.classList.remove("dark");
    delete document.documentElement.dataset.theme;
    api.get.mockReset();
    api.update.mockReset();
    api.get.mockResolvedValue({ color_theme: "tide", mode: "light" });
    api.update.mockResolvedValue({ color_theme: "tide", mode: "light" });
  });

  afterEach(() => {
    mounted.splice(0).forEach((wrapper) => wrapper.unmount());
    document.body.replaceChildren();
  });

  it("asks for nothing while signed out", async () => {
    await mountApp({ signedIn: false });

    useThemeStore().setColorTheme("sakura");
    await flushPromises();

    expect(api.get).not.toHaveBeenCalled();
    expect(api.update).not.toHaveBeenCalled();
  });

  it("takes the account's appearance when the session is already signed in", async () => {
    await mountApp({ signedIn: true });

    expect(api.get).toHaveBeenCalledTimes(1);
    expect(document.documentElement.dataset.theme).toBe("tide");
  });

  it("takes the account's appearance after signing in", async () => {
    await mountApp({ signedIn: false });

    useAuthStore().login("kaiser");
    await flushPromises();

    expect(api.get).toHaveBeenCalledTimes(1);
    expect(document.documentElement.dataset.theme).toBe("tide");
  });

  it("keeps the look and stops saving after signing out", async () => {
    await mountApp({ signedIn: true });

    useAuthStore().logout();
    await flushPromises();
    useThemeStore().setColorTheme("ember");
    await flushPromises();

    expect(api.update).not.toHaveBeenCalled();
    expect(document.documentElement.dataset.theme).toBe("ember");
    expect(localStorage.getItem("color-theme")).toBe("ember");
  });
});
