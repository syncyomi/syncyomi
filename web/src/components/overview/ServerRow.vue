<template>
  <section :aria-labelledby="titleId">
    <Card class="flex-row flex-wrap items-center gap-x-6 gap-y-1 px-4 py-2">
      <div class="flex min-w-0 flex-[1_1_320px] flex-wrap items-center gap-x-3">
        <h2 :id="titleId" class="flex items-center gap-2 py-2 font-medium">
          {{ title }}
          <span v-if="configLoading" class="inline-flex items-center">
            <span aria-hidden="true" class="inline-block h-4 w-14 animate-pulse rounded-md bg-primary/10" />
            <span class="sr-only">, loading the version</span>
          </span>
        </h2>
        <Button v-if="newVersion" as-child class="min-h-11 px-0" variant="link">
          <RouterLink :to="{ name: 'WhatsNew' }">{{ newVersion }} available</RouterLink>
        </Button>
      </div>
      <Button as-child class="min-h-11 px-0" variant="link">
        <RouterLink :to="{ name: 'Settings' }">Server settings</RouterLink>
      </Button>
    </Card>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { RouterLink } from "vue-router";
import { useQuery } from "@tanstack/vue-query";
import { configQuery } from "@/api/configQueries";
import { useAvailableRelease } from "@/api/updateQueries";
import { displayVersion, normalizeVersion } from "@/utils/version";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";

const titleId = useId();
const { data: config, isPending: configLoading } = useQuery(configQuery);
const release = useAvailableRelease();

const version = computed(() => (config.value?.version ? displayVersion(config.value.version) : ""));
const title = computed(() => (version.value ? `SyncYomi ${version.value}` : "SyncYomi"));
const newVersion = computed(() =>
  release.value ? displayVersion(normalizeVersion(release.value.tag_name)) : "",
);
</script>
