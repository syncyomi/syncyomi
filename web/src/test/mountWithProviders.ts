import { mount } from "@vue/test-utils";
import { QueryClient, VueQueryPlugin } from "@tanstack/vue-query";
import { defineComponent, h, type Component, type Plugin } from "vue";
import { createPinia, type Pinia } from "pinia";
import { Toaster } from "@/components/ui/sonner";

export const mountWithProviders = (
  component: Component,
  props: Record<string, unknown> = {},
  queryClient = new QueryClient(),
  pinia: Pinia = createPinia(),
  plugins: Plugin[] = [],
) => {
  const Root = defineComponent({
    render: () => [h(component, props), h(Toaster)],
  });
  const wrapper = mount(Root, {
    attachTo: document.body,
    global: { plugins: [[VueQueryPlugin, { queryClient }], pinia, ...plugins] },
  });
  return { wrapper, queryClient };
};

export const bodyText = (): string => document.body.textContent ?? "";

export const findButton = (name: string | RegExp, root: ParentNode = document.body) => {
  const button = [...root.querySelectorAll<HTMLButtonElement>("button")].find((candidate) => {
    const label = candidate.getAttribute("aria-label") ?? candidate.textContent?.trim() ?? "";
    return typeof name === "string" ? label === name : name.test(label);
  });
  if (!button) throw new Error(`No button named ${String(name)}`);
  return button;
};

export const dialog = (): HTMLElement => {
  const element = document.querySelector<HTMLElement>("[role='dialog'], [role='alertdialog']");
  if (!element) throw new Error("No dialog is open");
  return element;
};

export const isDialogOpen = (): boolean =>
  document.querySelector("[role='dialog'], [role='alertdialog']") !== null;
