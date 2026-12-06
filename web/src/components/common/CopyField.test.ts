import { afterEach, describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import CopyField from "./CopyField.vue";

describe("CopyField", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    document.body.innerHTML = "";
  });

  it("copies the real value when the field shows something else", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
    const wrapper = mount(CopyField, {
      attachTo: document.body,
      props: { value: "real-secret-key", subject: "API key" },
      slots: { default: "•••• 3f9a" },
    });

    expect(wrapper.text()).toContain("•••• 3f9a");
    expect(wrapper.html()).not.toContain("real-secret-key");

    const button = wrapper.get("button");
    expect(button.text().replace(/\s+/g, " ")).toBe("Copy API key");
    await button.trigger("click");

    expect(writeText).toHaveBeenCalledWith("real-secret-key");
    wrapper.unmount();
    vi.unstubAllGlobals();
  });
});
