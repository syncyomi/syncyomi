<template>
  <section
    :aria-labelledby="titleId"
    class="flex flex-wrap items-center gap-x-6 gap-y-1 rounded-lg border border-border bg-card px-4 py-2 text-card-foreground"
  >
    <div class="flex min-w-0 flex-[1_1_320px] flex-wrap items-center gap-x-3">
      <Skeleton v-if="configLoading" class="my-2.5 h-5 w-32" />
      <h2 v-else :id="titleId" class="py-2 font-medium">SyncYomi {{ version }}</h2>
      <RouterLink v-if="newVersion" :class="LINK_CLASS" :to="{ name: 'WhatsNew' }">
        {{ newVersion }} available
      </RouterLink>
    </div>
    <RouterLink :class="LINK_CLASS" :to="{ name: 'Settings' }">Server settings</RouterLink>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { RouterLink } from "vue-router";
import { useQuery } from "@tanstack/vue-query";
import { configQuery } from "@/api/configQueries";
import { useAvailableRelease } from "@/api/updateQueries";
import { displayVersion, normalizeVersion } from "@/utils/version";
import { Skeleton } from "@/components/ui/skeleton";

const LINK_CLASS =
  "inline-flex min-h-11 items-center rounded-sm font-medium text-link underline-offset-2 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring";

const titleId = useId();
const { data: config, isPending: configLoading } = useQuery(configQuery);
const release = useAvailableRelease();

const version = computed(() => (config.value?.version ? displayVersion(config.value.version) : ""));
const newVersion = computed(() =>
  release.value ? displayVersion(normalizeVersion(release.value.tag_name)) : "",
);
</script>
