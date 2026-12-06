import { beforeEach, describe, expect, it } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import PasswordStrengthMeter from "./PasswordStrengthMeter.vue";

const status = () => document.querySelector("[role='status']");

const mountMeter = async (password: string) => {
  const wrapper = mount(PasswordStrengthMeter, { props: { password, id: "strength" }, attachTo: document.body });
  await flushPromises();
  return wrapper;
};

describe("PasswordStrengthMeter", () => {
  beforeEach(() => {
    document.body.replaceChildren();
  });

  it("announces the strength once the meter appears", async () => {
    await mountMeter("abc");

    expect(status()?.textContent?.trim()).toBe("Too short. Use at least 8 characters.");
  });

  it("announces a new strength when it changes", async () => {
    const wrapper = await mountMeter("abc");

    await wrapper.setProps({ password: "Tr0ub4dor&3-horse-staple" });
    await flushPromises();

    expect(status()?.textContent?.trim()).toBe("Strong.");
  });

  it("keeps the announcement unchanged while the strength stays the same", async () => {
    const wrapper = await mountMeter("abc");
    const region = status();
    const before = region?.firstChild;

    await wrapper.setProps({ password: "abcd" });
    await flushPromises();

    expect(status()).toBe(region);
    expect(region?.firstChild).toBe(before);
    expect(region?.textContent?.trim()).toBe("Too short. Use at least 8 characters.");
  });

  it("keeps the announcement out of sight", async () => {
    await mountMeter("abc");

    expect(status()?.classList.contains("sr-only")).toBe(true);
  });
});
