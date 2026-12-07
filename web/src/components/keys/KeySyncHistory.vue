<template>
  <section :aria-labelledby="headingId" class="flex flex-col border-t border-border">
    <div class="flex flex-col px-4 pt-4 pb-1 sm:px-6">
      <div class="mb-1 flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <div class="flex min-w-0 flex-col gap-1">
          <h3 :id="headingId" class="text-sm leading-snug font-semibold">Sync history</h3>
          <p class="text-sm text-muted-foreground">What each sync changed, newest first.</p>
        </div>
        <ToggleGroup
          aria-label="Syncs to show"
          :model-value="filter"
          type="single"
          variant="outline"
          @update:model-value="chooseFilter"
        >
          <ToggleGroupItem
            v-for="option in SYNC_LOG_FILTERS"
            :key="option.value"
            class="px-3.5 text-muted-foreground"
            :value="option.value"
          >
            {{ option.label }}
          </ToggleGroupItem>
        </ToggleGroup>
      </div>

      <Alert v-if="olderMethod" class="mt-2" role="note">
        <AlertDescription>Devices on the older sync method are not listed.</AlertDescription>
      </Alert>

      <div v-if="log.isLoading.value" aria-busy="true" class="flex flex-col gap-3 py-3">
        <span class="sr-only">Loading sync history</span>
        <Skeleton class="h-10 w-full" />
        <Skeleton class="h-10 w-full" />
      </div>
      <LoadError
        v-else-if="log.isError.value && !entries.length"
        class="my-3"
        message="Could not load the sync history."
        @retry="log.refetch()"
      />
      <p v-else-if="!entries.length && !onlyOlderMethod" class="py-3 text-muted-foreground">
        {{ syncHistoryEmptyText(filter) }}
      </p>
      <ul v-else-if="entries.length" ref="list" :aria-busy="log.isPlaceholderData.value" class="flex flex-col">
        <Item
          v-for="row in rows"
          :key="row.id"
          as="li"
          class="items-start gap-x-4 gap-y-1 rounded-none px-0 not-first:border-t-border focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          size="sm"
          tabindex="-1"
        >
          <time
            class="basis-full text-sm text-muted-foreground tabular-nums sm:basis-44"
            :datetime="row.startedAt"
            :title="row.fullTime"
            >{{ row.time }}</time
          >
          <ItemContent class="min-w-0 basis-60">
            <ItemTitle class="w-full font-normal wrap-anywhere">
              <span><span class="font-medium">{{ row.device }}</span> {{ row.sentence }}</span>
            </ItemTitle>
            <ItemDescription v-if="row.detail" class="line-clamp-none">{{ row.detail }}</ItemDescription>
          </ItemContent>
          <ItemActions>
            <span class="text-sm text-muted-foreground tabular-nums">
              <span class="sr-only">Took </span>{{ row.duration }}
            </span>
          </ItemActions>
        </Item>
      </ul>
    </div>

    <div v-if="log.hasNextPage.value" class="border-t border-border px-4 py-3 sm:px-6">
      <Button
        class="min-h-11 px-4"
        :disabled="log.isFetchingNextPage.value"
        variant="outline"
        @click="showEarlier"
      >
        Show earlier syncs
      </Button>
    </div>
  </section>
</template>

<script lang="ts" setup>
import { computed, nextTick, ref, useId, useTemplateRef, watch } from "vue";
import { useInfiniteQuery, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { focusElement } from "@/lib/focus";
import { reloadSyncLog, syncLogQuery } from "@/api/syncQueries";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Item, ItemActions, ItemContent, ItemDescription, ItemTitle } from "@/components/ui/item";
import { Skeleton } from "@/components/ui/skeleton";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import LoadError from "@/components/common/LoadError.vue";
import { backupTimeLabel, formatBackupTime } from "./syncKeyModel";
import {
  SYNC_LOG_FILTERS,
  formatSyncDuration,
  hasOlderMethodDevice,
  hasNewSyncHistory,
  hasOnlyOlderMethodDevices,
  isSyncLogFilter,
  syncDetail,
  syncDeviceLabel,
  syncHistoryEmptyText,
  syncSentence,
} from "./syncHistoryModel";

const props = defineProps<{
  keyValue: string;
  status: SyncStatus | null | undefined;
  devices: readonly SyncDevice[];
  fetchedAt: number;
}>();

const headingId = useId();
const queryClient = useQueryClient();
const list = useTemplateRef<HTMLElement>("list");
const filter = ref<SyncLogFilter>("all");

const log = useInfiniteQuery(computed(() => syncLogQuery(props.keyValue, filter.value)));
const entries = computed(() => log.data.value?.pages.flatMap((page) => page.entries) ?? []);
const rows = computed(() =>
  entries.value.map((entry) => ({
    id: entry.id,
    startedAt: entry.started_at,
    time: backupTimeLabel(entry.started_at, props.fetchedAt),
    fullTime: formatBackupTime(entry.started_at),
    device: syncDeviceLabel(entry),
    sentence: syncSentence(entry),
    detail: syncDetail(entry),
    duration: formatSyncDuration(entry.duration_ms),
  })),
);

const olderMethod = computed(() => hasOlderMethodDevice(props.devices));
const onlyOlderMethod = computed(() => filter.value === "all" && hasOnlyOlderMethodDevices(props.devices));

const chooseFilter = (value: unknown) => {
  if (isSyncLogFilter(value)) filter.value = value;
};

const showEarlier = async () => {
  const shown = entries.value.length;
  const result = await log.fetchNextPage();
  if (result.isError) {
    toast.error("Could not load earlier syncs");
    return;
  }
  await nextTick();
  focusElement(list.value?.children[shown]);
};

watch(
  () => props.status,
  (current, previous) => {
    if (hasNewSyncHistory(previous, current)) void reloadSyncLog(queryClient, props.keyValue);
  },
);
</script>
