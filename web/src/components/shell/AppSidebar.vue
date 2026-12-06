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
                <span class="truncate font-semibold">SyncYomi</span>
                <span v-if="updateAvailable" class="flex items-center gap-1.5 truncate text-xs text-link"
                  ><span aria-hidden="true" class="size-1.5 shrink-0 rounded-full bg-link" /> Update available</span
                >
                <span v-else-if="serverVersion" class="truncate text-xs text-muted-foreground"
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
                :tooltip="link.label"
              >
                <RouterLink :to="{ name: link.name }" @click="closeSheetAfterNavigation">
                  <component :is="link.icon" aria-hidden="true" />
                  <span>{{ link.label }}</span>
                </RouterLink>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </nav>
      </SidebarGroup>

      <SidebarGroup class="mt-auto">
        <nav aria-label="Secondary">
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton
                as-child
                :class="NAV_ROW_CLASS"
                :is-active="route.name === 'WhatsNew'"
                tooltip="What's new"
              >
                <RouterLink :to="{ name: 'WhatsNew' }" @click="closeSheetAfterNavigation">
                  <Sparkles aria-hidden="true" />
                  <span
                    >What's new<span v-if="updateAvailable" class="sr-only"> (update available)</span></span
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
      <NavUser @navigate="closeSheetAfterNavigation" />
    </SidebarFooter>
    <SidebarRail />
  </Sidebar>
</template>

<script lang="ts" setup>
import { computed, watch } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { useQuery } from "@tanstack/vue-query";
import { Bell, KeyRound, LayoutDashboard, RefreshCw, ScrollText, Settings, Sparkles } from "@lucide/vue";
import { configQuery } from "@/api/configQueries";
import { useAvailableRelease } from "@/api/updateQueries";
import { displayVersion } from "@/utils/version";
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

const NAV_LINKS = [
  { name: "Overview", label: "Overview", icon: LayoutDashboard },
  { name: "Keys", label: "API keys", icon: KeyRound },
  { name: "Logs", label: "Logs", icon: ScrollText },
  { name: "Notifications", label: "Notifications", icon: Bell },
  { name: "Settings", label: "Settings", icon: Settings },
] as const;

const NAV_ROW_CLASS =
  "h-9 text-muted-foreground data-[active=true]:text-sidebar-accent-foreground";

const emit = defineEmits<{ sheetClosed: [] }>();

const route = useRoute();
const { isMobile, openMobile, setOpenMobile } = useSidebar();

const { data: config } = useQuery(configQuery);
const release = useAvailableRelease();

const updateAvailable = computed(() => release.value !== null);

const serverVersion = computed(() => {
  const version = config.value?.version;
  if (!version) return "";
  return displayVersion(version);
});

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
</script>
