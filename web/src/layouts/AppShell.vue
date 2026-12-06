<template>
  <SidebarProvider
    class="text-sm leading-normal text-foreground"
    :open="sidebarStore.open"
    @update:open="sidebarStore.setOpen"
  >
    <a
      class="sr-only rounded-md bg-background font-medium text-foreground focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:px-4 focus:py-3 focus:shadow-lg focus:outline-2 focus:outline-offset-2 focus:outline-ring"
      href="#main-content"
      @click.prevent="focusMain"
    >
      Skip to content
    </a>

    <AppSidebar @sheet-closed="focusHeadingUnlessPageTookFocus" />

    <SidebarInset id="main-content" ref="inset" class="min-w-0 outline-none md:border md:border-border" tabindex="-1">
      <SiteHeader>
        <template #title>
          <div ref="pageTitleSlot" class="flex min-w-0 flex-1" />
        </template>
      </SiteHeader>
      <div ref="pageBody" class="@container mx-auto flex w-full max-w-400 flex-col gap-5 p-4 md:p-6">
        <router-view />
      </div>
    </SidebarInset>

    <UpdatedDialog />
  </SidebarProvider>
</template>

<script lang="ts" setup>
import { computed, nextTick, provide, useTemplateRef, watch } from "vue";
import { useRoute } from "vue-router";
import { useEventListener } from "@vueuse/core";
import { SidebarInset, SidebarProvider } from "@/components/ui/sidebar";
import { useSidebarStore } from "@/store/sidebarStore";
import AppSidebar from "@/components/shell/AppSidebar.vue";
import SiteHeader from "@/components/shell/SiteHeader.vue";
import { PAGE_TITLE_TARGET } from "@/components/shell/pageTitle";
import UpdatedDialog from "@/components/whatsnew/UpdatedDialog.vue";

const SIDEBAR_SHORTCUT_KEY = "b";
const OPEN_DIALOG = "[role='dialog']:not([data-mobile='true']), [role='alertdialog']";

const route = useRoute();
const sidebarStore = useSidebarStore();
const inset = useTemplateRef<InstanceType<typeof SidebarInset>>("inset");
const pageBody = useTemplateRef<HTMLElement>("pageBody");
const pageTitleSlot = useTemplateRef<HTMLElement>("pageTitleSlot");

provide(PAGE_TITLE_TARGET, pageTitleSlot);

const mainElement = computed(() => {
  const element: unknown = inset.value?.$el;
  return element instanceof HTMLElement ? element : null;
});

const focusMain = () => {
  mainElement.value?.focus();
};

const focusPageHeading = () => {
  const main = mainElement.value;
  const heading = main?.querySelector<HTMLElement>("h1");
  (heading ?? main)?.focus();
};

const pageTookFocus = (): boolean => {
  const body = pageBody.value;
  return body !== null && body.contains(document.activeElement);
};

const focusHeadingUnlessPageTookFocus = async () => {
  await nextTick();
  if (!pageTookFocus()) focusPageHeading();
};

watch(() => route.fullPath, focusHeadingUnlessPageTookFocus, { flush: "post" });

const isEditable = (target: EventTarget | null): boolean =>
  target instanceof HTMLInputElement ||
  target instanceof HTMLTextAreaElement ||
  target instanceof HTMLSelectElement ||
  (target instanceof HTMLElement && target.isContentEditable);

const keepShortcutFromSidebar = (event: KeyboardEvent) => {
  if (event.key !== SIDEBAR_SHORTCUT_KEY || !(event.ctrlKey || event.metaKey)) return;
  if (isEditable(event.target) || document.querySelector(OPEN_DIALOG)) event.stopPropagation();
};

useEventListener(window, "keydown", keepShortcutFromSidebar, { capture: true });
</script>
