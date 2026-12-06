import { beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory } from "vue-router";
import { createPinia, setActivePinia } from "pinia";
import { useAuthStore } from "@/store/auth/authStore";

vi.hoisted(() => {
  window.APP = { baseUrl: "/" };
});

import { createAppRouter } from "./index";

const PROTECTED_PATHS = ["/overview", "/keys", "/logs", "/notifications", "/settings", "/whats-new"];

const landingPath = async (path: string) => {
  const router = createAppRouter(createMemoryHistory());
  await router.push(path);
  return router.currentRoute.value.path;
};

describe("router", () => {
  beforeEach(() => {
    localStorage.clear();
    setActivePinia(createPinia());
  });

  it.each(PROTECTED_PATHS)("sends a signed-out visit to %s to login", async (path) => {
    expect(await landingPath(path)).toBe("/login");
  });

  it.each(PROTECTED_PATHS)("opens %s when signed in", async (path) => {
    useAuthStore().login("kaiser");

    expect(await landingPath(path)).toBe(path);
  });

  it("sends an unknown path to the overview", async () => {
    useAuthStore().login("kaiser");

    expect(await landingPath("/no-such-page")).toBe("/overview");
  });

  it("sends the root path to the overview", async () => {
    useAuthStore().login("kaiser");

    expect(await landingPath("/")).toBe("/overview");
  });

  it("sends a signed-in visit to login to the overview", async () => {
    useAuthStore().login("kaiser");

    expect(await landingPath("/login")).toBe("/overview");
  });

  it("sends a signed-in visit to onboarding to the overview", async () => {
    useAuthStore().login("kaiser");

    expect(await landingPath("/onboard")).toBe("/overview");
  });
});
