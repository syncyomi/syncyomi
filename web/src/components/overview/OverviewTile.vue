<template>
  <Card class="min-w-0 gap-2 py-4">
    <CardHeader class="gap-1 px-4">
      <CardDescription class="leading-6">{{ tile.label }}</CardDescription>
      <template v-if="tile.loading">
        <Skeleton class="h-8 w-full max-w-28" />
        <span class="sr-only">Loading</span>
      </template>
      <p v-else class="text-2xl leading-tight font-semibold tabular-nums break-words">
        <RelativeTime v-if="tile.time" :value="tile.time" /><template v-else>{{ tile.value }}</template>
      </p>
    </CardHeader>
    <CardFooter v-if="!tile.loading && tile.detail" class="px-4 text-[0.8125rem] break-words text-muted-foreground">
      {{ tile.detail }}
    </CardFooter>
  </Card>
</template>

<script lang="ts" setup>
import { Card, CardDescription, CardFooter, CardHeader } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import RelativeTime from "@/components/common/RelativeTime.vue";
import type { OverviewTileModel } from "./overviewModel";

defineProps<{ tile: OverviewTileModel }>();
</script>
