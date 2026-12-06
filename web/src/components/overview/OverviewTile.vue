<template>
  <div class="flex min-w-0 flex-col gap-0.5 rounded-lg border border-border bg-card p-4 text-card-foreground">
    <dt class="text-[13px] text-muted-foreground">{{ tile.label }}</dt>
    <dd v-if="tile.loading">
      <Skeleton class="mt-1 h-7 w-full max-w-28" />
      <span class="sr-only">Loading</span>
    </dd>
    <template v-else>
      <dd class="text-[22px] leading-tight font-semibold break-words">
        <RelativeTime v-if="tile.time" :value="tile.time" /><template v-else>{{ tile.value }}</template>
      </dd>
      <dd v-if="tile.detail" class="text-[13px] break-words text-muted-foreground">{{ tile.detail }}</dd>
    </template>
  </div>
</template>

<script lang="ts" setup>
import { Skeleton } from "@/components/ui/skeleton";
import RelativeTime from "@/components/common/RelativeTime.vue";
import type { OverviewTileModel } from "./overviewModel";

defineProps<{ tile: OverviewTileModel }>();
</script>
