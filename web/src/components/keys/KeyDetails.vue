<template>
  <div class="flex flex-col">
    <dl class="grid grid-cols-2 gap-3 px-4 pb-4 sm:px-5 sm:pb-5 md:grid-cols-3">
      <div :class="TILE_CLASS">
        <dt class="text-[13px] text-muted-foreground">Library</dt>
        <template v-if="libraryCounts">
          <dd class="text-xl font-semibold">{{ libraryCounts.manga }}</dd>
          <dd class="text-[13px] text-muted-foreground">{{ libraryCounts.rest }}</dd>
        </template>
        <template v-else>
          <dd class="text-xl font-semibold">Not counted yet</dd>
          <dd class="text-[13px] text-muted-foreground">Counts show after a sync from an up-to-date app.</dd>
        </template>
      </div>

      <div :class="TILE_CLASS">
        <dt class="text-[13px] text-muted-foreground">Devices</dt>
        <template v-if="devicesQuery.isLoading.value">
          <dd><Skeleton class="mt-1 h-6 w-24" /></dd>
        </template>
        <template v-else>
          <dd class="text-xl font-semibold">{{ countOf(devices.length, "device", "devices") }}</dd>
          <dd v-if="deviceSummary" class="text-[13px] text-muted-foreground">{{ deviceSummary }}</dd>
        </template>
      </div>

      <div :class="cn(TILE_CLASS, 'col-span-2 md:col-span-1')">
        <dt class="text-[13px] text-muted-foreground">Server backup</dt>
        <dd class="text-xl font-semibold">{{ backupSize }}</dd>
        <dd v-if="backupSavedAt || backupNext" class="text-[13px] text-muted-foreground">
          <template v-if="backupSavedAt">Saved <RelativeTime :value="backupSavedAt" /></template
          ><template v-if="backupSavedAt && backupNext"> · </template>{{ backupNext }}
        </dd>
      </div>
    </dl>

    <p
      v-if="olderMethodNotice"
      class="mx-4 mb-4 rounded-md border border-amber-300 bg-amber-50 px-4 py-3 text-amber-900 sm:mx-5 dark:border-amber-900 dark:bg-[#2A1F08] dark:text-amber-200"
    >
      {{ olderMethodNotice }}
    </p>

    <KeyDevices
      :api-key="apiKey"
      :devices="devices"
      :is-loading="devicesQuery.isLoading.value"
      :seq="status?.seq"
    />
    <KeyBackups :api-key="apiKey" :fetched-at="fetchedAt" :status="status" />
  </div>
</template>

<script lang="ts" setup>
import { computed } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { cn } from "@/lib/utils";
import { APIClient } from "@/api/APIClient";
import { Skeleton } from "@/components/ui/skeleton";
import KeyBackups from "./KeyBackups.vue";
import KeyDevices from "./KeyDevices.vue";
import RelativeTime from "./RelativeTime.vue";
import { useKeyStatus } from "./useKeyStatus";
import {
  backupSchedule,
  countOf,
  deviceLag,
  deviceName,
  formatBytes,
  LEGACY_DEVICE_ID,
  usesOlderSyncMethod,
  visibleDevices,
} from "./syncKeyModel";

const TILE_CLASS =
  "flex min-w-0 flex-col gap-0.5 rounded-lg border border-border bg-sidebar px-4 py-3.5";
const NAME_LIST = new Intl.ListFormat("en-US", { style: "long", type: "conjunction" });

const props = defineProps<{ apiKey: string }>();

const { status, fetchedAt } = useKeyStatus(props.apiKey);

const devicesQuery = useQuery({
  queryKey: ["syncDevices", props.apiKey],
  queryFn: () => APIClient.sync.devices(props.apiKey),
  retry: false,
  refetchOnWindowFocus: false,
});

const allDevices = computed(() => devicesQuery.data.value ?? []);
const devices = computed(() => visibleDevices(allDevices.value));

const libraryCounts = computed(() => {
  const current = status.value;
  if (!current || ((current.manga_count ?? 0) === 0 && (current.category_count ?? 0) === 0)) {
    return null;
  }
  return {
    manga: countOf(current.manga_count ?? 0, "manga", "manga"),
    rest: `${countOf(current.chapter_count ?? 0, "chapter", "chapters")} · ${countOf(current.category_count ?? 0, "category", "categories")}`,
  };
});

const deviceSummary = computed(() => {
  const lags = devices.value.map((device) => deviceLag(device, status.value?.seq));
  const upToDate = lags.filter((lag) => lag === 0).length;
  const behind = lags.filter((lag) => lag !== null && lag > 0).length;
  const parts = [
    upToDate ? `${upToDate} up to date` : "",
    behind ? `${behind} behind` : "",
  ].filter(Boolean);
  return parts.join(" · ");
});

const schedule = computed(() => backupSchedule(status.value, fetchedAt.value));

const backupSize = computed(() => {
  const size = status.value?.data_size ?? 0;
  return size && !schedule.value.isFirstPending ? formatBytes(size) : "Not saved yet";
});

const backupSavedAt = computed(() =>
  status.value?.data_size ? (status.value.data_updated_at ?? null) : null,
);

const backupNext = computed(() => {
  const { isUpdating, dueIn } = schedule.value;
  if (isUpdating) return "updating now";
  return dueIn ? `next ${dueIn}` : "";
});

const olderMethodNotice = computed(() => {
  if (!usesOlderSyncMethod(status.value, allDevices.value)) return null;
  const named = devices.value
    .filter((device) => device.protocol === "v1" && device.device_id !== LEGACY_DEVICE_ID)
    .map(deviceName);
  if (named.length === 0) {
    return "A device on this key still uses the older sync method. Updating the app on it makes syncing faster.";
  }
  return named.length === 1
    ? `${named[0]} still uses the older sync method. Updating the app on it makes syncing faster.`
    : `${NAME_LIST.format(named)} still use the older sync method. Updating the app on them makes syncing faster.`;
});
</script>
