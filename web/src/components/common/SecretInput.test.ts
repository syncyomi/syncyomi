import { afterEach, describe, expect, it } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { ref } from "vue";
import SecretInput from "./SecretInput.vue";

const mountSecret = (attrs: Record<string, unknown> = {}) => {
  const value = ref("hunter22");
  const wrapper = mount(SecretInput, {
    attachTo: document.body,
    props: {
      modelValue: value.value,
      "onUpdate:modelValue": (next: string) => {
        value.value = next;
      },
      noun: "password",
    },
    attrs,
  });
  return { wrapper, value };
};

const input = (): HTMLInputElement => {
  const element = document.querySelector("input");
  if (!(element instanceof HTMLInputElement)) throw new Error("No input");
  return element;
};

const toggle = (): HTMLButtonElement => {
  const element = document.querySelector("button");
  if (!(element instanceof HTMLButtonElement)) throw new Error("No toggle");
  return element;
};

describe("SecretInput", () => {
  afterEach(() => {
    document.body.replaceChildren();
  });

  it("puts the passed attributes on the input and keeps the autocomplete hint when revealed", async () => {
    mountSecret({ id: "secret", autocomplete: "current-password", "aria-describedby": "hint", name: "pw" });

    expect(input().id).toBe("secret");
    expect(input().getAttribute("aria-describedby")).toBe("hint");
    expect(input().getAttribute("name")).toBe("pw");
    expect(input().type).toBe("password");
    expect(input().getAttribute("autocomplete")).toBe("current-password");
    expect(input().getAttribute("spellcheck")).toBe("false");

    toggle().click();
    await flushPromises();

    expect(input().type).toBe("text");
    expect(input().getAttribute("autocomplete")).toBe("current-password");
  });

  it("defaults to a new password hint", () => {
    mountSecret();

    expect(input().getAttribute("autocomplete")).toBe("new-password");
  });

  it("names the toggle after what it shows and keeps it out of form submission", async () => {
    mountSecret();

    expect(toggle().type).toBe("button");
    expect(toggle().getAttribute("aria-label")).toBe("Show password");
    expect(toggle().textContent?.trim()).toBe("Show");

    toggle().click();
    await flushPromises();

    expect(toggle().getAttribute("aria-label")).toBe("Hide password");
    expect(toggle().textContent?.trim()).toBe("Hide");
  });

  it("binds the value both ways", async () => {
    const { value } = mountSecret();

    expect(input().value).toBe("hunter22");
    input().value = "changed";
    input().dispatchEvent(new Event("input"));
    await flushPromises();

    expect(value.value).toBe("changed");
  });

  it("focuses, selects and hides on request", async () => {
    const { wrapper } = mountSecret();
    toggle().click();
    await flushPromises();

    wrapper.vm.select();
    expect(document.activeElement).toBe(input());
    expect(input().selectionStart).toBe(0);
    expect(input().selectionEnd).toBe("hunter22".length);

    wrapper.vm.hide();
    await flushPromises();
    expect(input().type).toBe("password");

    input().blur();
    wrapper.vm.focus();
    expect(document.activeElement).toBe(input());
  });
});
