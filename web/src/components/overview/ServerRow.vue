<template>
  <section
    :aria-labelledby="titleId"
    class="flex flex-wrap items-center gap-x-6 gap-y-1 rounded-lg border border-border bg-card px-4 py-2 text-card-foreground"
  >
    <div class="flex min-w-0 flex-[1_1_320px] flex-wrap items-center gap-x-3">
      <h2 :id="titleId" class="flex items-center gap-2 py-2 font-medium">
        {{ title }}
        <span v-if="configLoading" class="inline-flex items-center">
          <span aria-hidden="true" class="inline-block h-4 w-14 animate-pulse rounded-md bg-primary/10" />
          <span class="sr-only">, loading the version</span>
        </span>
      </h2>
      <RouterLink v-if="newVersion" :class="TEXT_LINK" :to="{ name: 'WhatsNew' }">
        {{ newVersion }} available
      </RouterLink>
    </div>
    <RouterLink :class="TEXT_LINK" :to="{ name: 'Settings' }">Server settings</RouterLink>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { RouterLink } from "vue-router";
import { useQuery } from "@tanstack/vue-query";
import { configQuery } from "@/api/configQueries";
import { useAvailableRelease } from "@/api/updateQueries";
import { displayVersion, normalizeVersion } from "@/utils/version";
import { TEXT_LINK } from "@/components/common/linkStyles";

const titleId = useId();
const { data: config, isPending: configLoading } = useQuery(configQuery);
const release = useAvailableRelease();

const version = computed(() => (config.value?.version ? displayVersion(config.value.version) : ""));
const title = computed(() => (version.value ? `SyncYomi ${version.value}` : "SyncYomi"));
const newVersion = computed(() =>
  release.value ? displayVersion(normalizeVersion(release.value.tag_name)) : "",
);
</script>
