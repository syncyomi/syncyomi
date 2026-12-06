<template>
  <div class="flex flex-col">
    <div v-if="health === 'failed' && status" class="px-4 pb-4 sm:px-5 sm:pb-5">
      <KeyFailurePanel :status="status" />
    </div>

    <dl class="grid grid-cols-2 gap-3 px-4 pb-4 sm:px-5 sm:pb-5 md:grid-cols-3">
      <div :class="TILE_CLASS">
        <dt class="text-[13px] text-muted-foreground">Library</dt>
        <dd v-if="statusLoading"><Skeleton class="mt-1 h-6 w-24" /></dd>
        <template v-else-if="library">
          <dd class="text-xl font-semibold">{{ library.manga }}</dd>
          <dd class="text-[13px] text-muted-foreground">{{ library.rest }}</dd>
        </template>
        <template v-else>
          <dd class="text-xl font-semibold">Not counted yet</dd>
          <dd class="text-[13px] text-muted-foreground">Counts show after a sync from an up-to-date app.</dd>
        </template>
      </div>

      <div :class="TILE_CLASS">
        <dt class="text-[13px] text-muted-foreground">Devices</dt>
        <dd v-if="devices.isLoading.value || statusLoading"><Skeleton class="mt-1 h-6 w-24" /></dd>
        <template v-else>
          <dd class="text-xl font-semibold">{{ countOf(shownDevices.length, "device", "devices") }}</dd>
          <dd v-if="summary" class="text-[13px] text-muted-foreground">{{ summary }}</dd>
        </template>
      </div>

      <div :class="cn(TILE_CLASS, 'col-span-2 md:col-span-1')">
        <dt class="text-[13px] text-muted-foreground">Server backup</dt>
        <dd v-if="statusLoading"><Skeleton class="mt-1 h-6 w-24" /></dd>
        <template v-else>
          <dd class="text-xl font-semibold">{{ backup.size }}</dd>
          <dd v-if="backup.savedAt || backup.next" class="text-[13px] text-muted-foreground">
            <template v-if="backup.savedAt">Saved <RelativeTime :value="backup.savedAt" /></template
            ><template v-if="backup.savedAt && backup.next"> · </template>{{ backup.next }}
          </dd>
        </template>
      </div>
    </dl>

    <p
      v-if="notice"
      class="mx-4 mb-4 rounded-md border border-amber-300 bg-amber-50 px-4 py-3 text-amber-900 sm:mx-5 dark:border-amber-900 dark:bg-[#2A1F08] dark:text-amber-200"
    >
      {{ notice }}
    </p>

    <KeyDevices
      :devices="shownDevices"
      :is-loading="devices.isLoading.value"
      :key-value="keyValue"
      :seq="status?.seq"
    />
    <KeyBackups :fetched-at="fetchedAt" :key-value="keyValue" :status="status" />
  </div>
</template>

<script lang="ts" setup>
import { computed } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { cn } from "@/lib/utils";
import { countOf } from "@/utils/count";
import { devicesQuery } from "@/api/syncQueries";
import { Skeleton } from "@/components/ui/skeleton";
import KeyBackups from "./KeyBackups.vue";
import KeyDevices from "./KeyDevices.vue";
import KeyFailurePanel from "./KeyFailurePanel.vue";
import RelativeTime from "@/components/common/RelativeTime.vue";
import { useKeyStatus } from "./useKeyStatus";
import {
  backupSchedule,
  backupTile,
  deviceSummary,
  libraryCounts,
  olderMethodNotice,
  visibleDevices,
} from "./syncKeyModel";

const TILE_CLASS =
  "flex min-w-0 flex-col gap-0.5 rounded-lg border border-border bg-sidebar px-4 py-3.5";

const props = defineProps<{ keyValue: string }>();

const { status, health, isLoading: statusLoading, fetchedAt } = useKeyStatus(props.keyValue);
const devices = useQuery(devicesQuery(props.keyValue));

const allDevices = computed(() => devices.data.value ?? []);
const shownDevices = computed(() => visibleDevices(allDevices.value));
const library = computed(() => libraryCounts(status.value));
const summary = computed(() => deviceSummary(shownDevices.value, status.value?.seq));
const backup = computed(() => backupTile(status.value, backupSchedule(status.value, fetchedAt.value)));
const notice = computed(() => olderMethodNotice(status.value, allDevices.value));
</script>
