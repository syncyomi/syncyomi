<template>
  <div class="flex min-h-svh bg-background text-sm leading-normal text-foreground">
    <a
      class="sr-only rounded-md bg-background font-medium text-foreground focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:px-4 focus:py-3 focus:shadow-lg focus:outline-2 focus:outline-offset-2 focus:outline-ring"
      href="#main-content"
      @click.prevent="focusMain"
    >
      Skip to content
    </a>

    <aside
      class="hidden w-56 shrink-0 border-r border-sidebar-border bg-sidebar text-sidebar-foreground md:block"
    >
      <div class="sticky top-0 h-svh overflow-y-auto">
        <AppSidebar />
      </div>
    </aside>

    <div class="flex min-w-0 flex-1 flex-col">
      <header
        class="sticky top-0 z-40 flex h-14 items-center gap-2 border-b border-sidebar-border bg-sidebar px-2 text-sidebar-foreground md:hidden"
      >
        <Sheet v-model:open="menuOpen">
          <SheetTrigger as-child>
            <Button
              aria-label="Open menu"
              class="size-11 focus-visible:ring-0 focus-visible:outline-solid focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring dark:hover:bg-sidebar-accent"
              size="icon"
              variant="ghost"
            >
              <MenuIcon class="size-5" />
            </Button>
          </SheetTrigger>
          <SheetContent
            :aria-describedby="undefined"
            class="w-64 gap-0 border-sidebar-border bg-sidebar text-sm text-sidebar-foreground motion-reduce:animate-none motion-reduce:transition-none"
            side="left"
            @close-auto-focus="onMenuCloseAutoFocus"
          >
            <SheetTitle class="sr-only">Menu</SheetTitle>
            <AppSidebar @navigate="closeMenuForNavigation" />
          </SheetContent>
        </Sheet>
        <span class="text-base font-semibold">SyncYomi</span>
      </header>

      <main
        id="main-content"
        ref="mainElement"
        class="flex-1 px-4 py-6 outline-none md:p-8"
        tabindex="-1"
      >
        <div class="flex w-full max-w-240 flex-col gap-5">
          <router-view />
        </div>
      </main>
    </div>

    <UpdatedDialog />
  </div>
</template>

<script lang="ts" setup>
import { nextTick, ref, useTemplateRef, watch } from "vue";
import { useRoute } from "vue-router";
import { useMediaQuery } from "@vueuse/core";
import { MenuIcon } from "@lucide/vue";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import AppSidebar from "@/components/shell/AppSidebar.vue";
import UpdatedDialog from "@/components/whatsnew/UpdatedDialog.vue";

const SIDEBAR_LAYOUT_QUERY = "(min-width: 48rem)";

const route = useRoute();
const mainElement = useTemplateRef<HTMLElement>("mainElement");
const isSidebarLayout = useMediaQuery(SIDEBAR_LAYOUT_QUERY);
const menuOpen = ref(false);
let navigatedFromMenu = false;

const focusMain = () => {
  mainElement.value?.focus();
};

const focusPageHeading = () => {
  const main = mainElement.value;
  const heading = main?.querySelector<HTMLElement>("h1");
  (heading ?? main)?.focus();
};

const onMenuCloseAutoFocus = (event: Event) => {
  if (!navigatedFromMenu && !isSidebarLayout.value) return;
  navigatedFromMenu = false;
  event.preventDefault();
  focusPageHeading();
};

const closeMenuForNavigation = () => {
  if (!menuOpen.value) return;
  navigatedFromMenu = true;
  menuOpen.value = false;
};

const pageTookFocus = (): boolean => {
  const main = mainElement.value;
  const active = document.activeElement;
  return main !== null && active !== main && main.contains(active);
};

watch(
  () => route.fullPath,
  async () => {
    closeMenuForNavigation();
    await nextTick();
    if (!pageTookFocus()) focusPageHeading();
  },
  { flush: "post" },
);

watch(isSidebarLayout, (sidebarLayout) => {
  if (sidebarLayout) menuOpen.value = false;
});
</script>
