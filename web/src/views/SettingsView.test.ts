import { afterEach, describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";

vi.mock("@/components/settings/AppearanceSettings.vue", async () => {
  const { h } = await import("vue");
  return { default: { render: () => h("section", { "data-settings": "appearance" }) } };
});
vi.mock("@/components/settings/ServerSettings.vue", async () => {
  const { h } = await import("vue");
  return { default: { render: () => h("section", { "data-settings": "server" }) } };
});
vi.mock("@/components/settings/PasswordSettings.vue", async () => {
  const { h } = await import("vue");
  return { default: { render: () => h("section", { "data-settings": "password" }) } };
});
vi.mock("@/components/settings/PasskeySettings.vue", async () => {
  const { h } = await import("vue");
  return { default: { render: () => h("section", { "data-settings": "passkeys" }) } };
});

import SettingsView from "./SettingsView.vue";

describe("SettingsView", () => {
  afterEach(() => {
    document.body.replaceChildren();
  });

  it("reads appearance, then server, then password, then passkeys, whatever the columns", () => {
    mount(SettingsView, { attachTo: document.body });

    const order = [...document.querySelectorAll<HTMLElement>("[data-settings]")].map(
      (element) => element.dataset.settings,
    );
    expect(order).toEqual(["appearance", "server", "password", "passkeys"]);
  });
});
