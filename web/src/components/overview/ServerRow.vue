<template>
  <section :aria-labelledby="titleId">
    <Card class="flex-row flex-wrap items-center gap-x-6 gap-y-1 px-4 py-2">
      <div class="flex min-w-0 flex-[1_1_20rem] flex-wrap items-center gap-x-3">
        <div class="flex min-w-0 flex-col py-2">
          <h2 :id="titleId" class="flex items-center gap-2 text-[0.9375rem] font-semibold">
            {{ title }}
            <span v-if="configLoading" class="inline-flex items-center">
              <span aria-hidden="true" class="inline-block h-4 w-14 animate-pulse rounded-md bg-primary/10" />
              <span class="sr-only">, loading the version</span>
            </span>
          </h2>
          <p v-if="latestCheckedAt" class="text-[0.8125rem] text-muted-foreground">
            You are on the latest version. Checked <RelativeTime :value="latestCheckedAt" />.
          </p>
        </div>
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
import { latestReleaseQuery, updateStatusQuery } from "@/api/updateQueries";
import { availableRelease } from "@/domain/updates";
import { displayVersion, normalizeVersion } from "@/utils/version";
import RelativeTime from "@/components/common/RelativeTime.vue";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";

const DATABASE_NAMES = { postgres: "PostgreSQL", sqlite: "SQLite" } as const;

const titleId = useId();
const { data: config, isPending: configLoading } = useQuery(configQuery);
const serverVersion = computed(() => config.value?.version);
const latest = useQuery(latestReleaseQuery(serverVersion));
const updateStatus = useQuery(updateStatusQuery(serverVersion));

const release = computed(() => availableRelease(latest.data.value, serverVersion.value));
const title = computed(() =>
  [
    serverVersion.value ? `SyncYomi ${displayVersion(serverVersion.value)}` : "SyncYomi",
    config.value?.database_type && DATABASE_NAMES[config.value.database_type],
  ]
    .filter(Boolean)
    .join(" · "),
);
const newVersion = computed(() =>
  release.value ? displayVersion(normalizeVersion(release.value.tag_name)) : "",
);
const latestCheckedAt = computed(() =>
  latest.isSuccess.value && !release.value ? (updateStatus.data.value?.checked_at ?? "") : "",
);
</script>
