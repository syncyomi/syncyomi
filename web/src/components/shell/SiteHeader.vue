<template>
  <header class="flex h-12 shrink-0 items-center gap-2 border-b border-border px-4">
    <SidebarTrigger
      aria-keyshortcuts="Control+B Meta+B"
      aria-label="Toggle sidebar"
      class="-ml-1"
      :aria-expanded="sidebarShown"
    />
    <Separator class="mx-1 data-[orientation=vertical]:h-4" orientation="vertical" />
    <slot name="title" />
    <Badge v-if="newVersion" as-child class="min-h-7 px-2.5 text-link max-md:min-h-11" variant="outline">
      <RouterLink :to="{ name: 'WhatsNew' }">{{ newVersion }} available</RouterLink>
    </Badge>
  </header>
</template>

<script lang="ts" setup>
import { computed } from "vue";
import { RouterLink } from "vue-router";
import { useAvailableRelease } from "@/api/updateQueries";
import { displayVersion, normalizeVersion } from "@/utils/version";
import { Badge } from "@/components/ui/badge";
import { Separator } from "@/components/ui/separator";
import { SidebarTrigger, useSidebar } from "@/components/ui/sidebar";

const { isMobile, open, openMobile } = useSidebar();
const release = useAvailableRelease();

const sidebarShown = computed(() => (isMobile.value ? openMobile.value : open.value));
const newVersion = computed(() =>
  release.value ? displayVersion(normalizeVersion(release.value.tag_name)) : "",
);
</script>
