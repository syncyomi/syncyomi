import { beforeEach, describe, expect, it } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { defineComponent, h, provide, shallowRef } from "vue";
import PageHeader from "./PageHeader.vue";
import { PAGE_TITLE_TARGET } from "./pageTitle";

const actions = () => h("button", { type: "button" }, "New API key");

const Shell = defineComponent({
  props: { title: { type: String, required: true }, description: { type: String, required: true } },
  setup(props) {
    const titleSlot = shallowRef<HTMLElement | null>(null);
    provide(PAGE_TITLE_TARGET, titleSlot);
    return () => [
      h("header", [h("div", { ref: titleSlot })]),
      h("section", [h(PageHeader, { title: props.title, description: props.description }, { actions })]),
    ];
  },
});

const textOf = (element: Element | null | undefined): string => (element?.textContent ?? "").replace(/\s+/g, " ").trim();

describe("PageHeader", () => {
  beforeEach(() => {
    document.body.replaceChildren();
  });

  it("puts the title in the shell's header bar and the description and actions in the page", async () => {
    mount(Shell, {
      attachTo: document.body,
      props: { title: "API keys", description: "Devices that use the same key share one library." },
    });
    await flushPromises();

    expect(document.querySelectorAll("h1")).toHaveLength(1);
    expect(textOf(document.querySelector("header h1"))).toBe("API keys");
    const sentence = document.querySelector("section p");
    expect(textOf(sentence)).toBe("Devices that use the same key share one library.");
    expect(textOf(sentence?.parentElement?.querySelector("button"))).toBe("New API key");
  });

  it("keeps the title with the page when no shell holds a header bar", () => {
    mount(PageHeader, {
      attachTo: document.body,
      props: { title: "Logs", description: "What the server is doing, live." },
    });

    expect(document.querySelectorAll("h1")).toHaveLength(1);
    expect(textOf(document.querySelector("h1"))).toBe("Logs");
  });

  it("focuses its title in the header bar on request", async () => {
    const wrapper = mount(Shell, { attachTo: document.body, props: { title: "API keys", description: "" } });
    await flushPromises();

    const focused = wrapper.findComponent(PageHeader).vm.focusTitle();

    expect(focused).toBe(true);
    expect(document.activeElement?.tagName).toBe("H1");
    expect(document.activeElement?.closest("header")).not.toBeNull();
  });
});
