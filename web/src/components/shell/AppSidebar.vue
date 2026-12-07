<template>
  <Sidebar collapsible="icon" variant="inset">
    <SidebarHeader>
      <SidebarMenu>
        <SidebarMenuItem>
          <SidebarMenuButton as-child size="lg">
            <RouterLink :to="{ name: 'Overview' }" @click="closeSheetAfterNavigation">
              <span
                class="flex size-8 shrink-0 items-center justify-center rounded-lg bg-sidebar-primary text-sidebar-primary-foreground"
              >
                <RefreshCw aria-hidden="true" class="size-4" />
              </span>
              <span class="grid min-w-0 flex-1 leading-tight">
                <span class="truncate font-heading font-semibold">SyncYomi</span>
                <span v-if="serverVersion" class="truncate text-xs text-muted-foreground"
                  ><span class="sr-only"> version </span>{{ serverVersion }}</span
                >
              </span>
            </RouterLink>
          </SidebarMenuButton>
        </SidebarMenuItem>
      </SidebarMenu>
    </SidebarHeader>

    <SidebarContent>
      <SidebarGroup>
        <nav aria-label="Main">
          <SidebarMenu>
            <SidebarMenuItem v-for="link in NAV_LINKS" :key="link.name">
              <SidebarMenuButton
                as-child
                :class="NAV_ROW_CLASS"
                :is-active="route.name === link.name"
                :tooltip="tooltipWhenCollapsed(link.label)"
              >
                <RouterLink :to="{ name: link.name }" @click="closeSheetAfterNavigation">
                  <component :is="link.icon" aria-hidden="true" />
                  <span>
                    {{ link.label }}
                    <span v-if="badgeFor(link.name)" class="sr-only">({{ badgeFor(link.name) }})</span>
                  </span>
                </RouterLink>
              </SidebarMenuButton>
              <SidebarMenuBadge v-if="badgeFor(link.name)" aria-hidden="true" class="px-0">
                <Badge class="py-0" variant="outline">{{ badgeFor(link.name) }}</Badge>
              </SidebarMenuBadge>
            </SidebarMenuItem>
          </SidebarMenu>
        </nav>
      </SidebarGroup>

      <SidebarGroup class="mt-auto">
        <nav aria-label="More">
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton
                as-child
                :class="NAV_ROW_CLASS"
                :is-active="route.name === 'WhatsNew'"
                :tooltip="tooltipWhenCollapsed(WHATS_NEW_LABEL)"
              >
                <RouterLink :to="{ name: 'WhatsNew' }" @click="closeSheetAfterNavigation">
                  <Sparkles aria-hidden="true" />
                  <span
                    >{{ WHATS_NEW_LABEL }}<span v-if="updateAvailable" class="sr-only"> (update available)</span></span
                  >
                </RouterLink>
              </SidebarMenuButton>
              <SidebarMenuBadge v-if="updateAvailable" aria-hidden="true" class="px-0">
                <Badge class="py-0" variant="outline">Update</Badge>
              </SidebarMenuBadge>
            </SidebarMenuItem>
          </SidebarMenu>
        </nav>
      </SidebarGroup>
    </SidebarContent>

    <SidebarFooter>
      <NavUser />
    </SidebarFooter>
    <SidebarRail />
  </Sidebar>
</template>

<script lang="ts" setup>
import { computed, nextTick, watch } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { useQuery } from "@tanstack/vue-query";
import { Bell, KeyRound, LayoutDashboard, RefreshCw, ScrollText, Settings, Sparkles } from "@lucide/vue";
import { configQuery } from "@/api/configQueries";
import { useAvailableRelease } from "@/api/updateQueries";
import { displayVersion } from "@/utils/version";
import { formatCount } from "@/utils/count";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
  useSidebar,
} from "@/components/ui/sidebar";
import { Badge } from "@/components/ui/badge";
import NavUser from "./NavUser.vue";
import { useSyncingCount } from "./useSyncingCount";

const NAV_LINKS = [
  { name: "Overview", label: "Overview", icon: LayoutDashboard },
  { name: "Keys", label: "API keys", icon: KeyRound },
  { name: "Logs", label: "Logs", icon: ScrollText },
  { name: "Notifications", label: "Notifications", icon: Bell },
  { name: "Settings", label: "Settings", icon: Settings },
] as const;

const WHATS_NEW_LABEL = "What's new";

const NAV_ROW_CLASS =
  "h-9 text-muted-foreground data-[active=true]:text-sidebar-accent-foreground";

const emit = defineEmits<{ sheetClosed: [] }>();

const route = useRoute();
const { isMobile, openMobile, setOpenMobile, state } = useSidebar();

const { data: config } = useQuery(configQuery);
const release = useAvailableRelease();

const updateAvailable = computed(() => release.value !== null);

const syncing = useSyncingCount();

const badgeFor = (page: (typeof NAV_LINKS)[number]["name"]): string | null =>
  page === "Keys" && syncing.value > 0 ? `${formatCount(syncing.value)} syncing` : null;

const serverVersion = computed(() => {
  const version = config.value?.version;
  if (!version) return "";
  return displayVersion(version);
});

const tooltipWhenCollapsed = (label: string): string | undefined =>
  state.value === "collapsed" && !isMobile.value ? label : undefined;

const closeSheet = () => {
  if (!openMobile.value) return;
  setOpenMobile(false);
  emit("sheetClosed");
};

const closeSheetAfterNavigation = () => {
  if (isMobile.value) closeSheet();
};

watch(isMobile, (mobile) => {
  if (!mobile) closeSheet();
});

watch(() => route.fullPath, closeSheet);

const DESKTOP_MENU_BUTTONS = "[data-slot='sidebar'][data-state] [data-sidebar='menu-button']";

const desktopMenuButtons = (): HTMLElement[] => [...document.querySelectorAll<HTMLElement>(DESKTOP_MENU_BUTTONS)];

/** Tooltips wrap the menu buttons only while collapsed, so toggling re-creates them and focus has to follow. */
const keepMenuButtonFocus = async () => {
  const focused = desktopMenuButtons().findIndex((button) => button === document.activeElement);
  if (focused < 0) return;
  await nextTick();
  if (document.activeElement === document.body) desktopMenuButtons()[focused]?.focus();
};

watch(state, keepMenuButtonFocus, { flush: "pre" });
</script>
