<template>
  <div class="@container flex flex-col">
    <div v-if="health === 'failed' && status" class="px-4 pb-4 sm:px-5 sm:pb-5">
      <KeyFailurePanel :device="shownDeviceName(status.last_device, allDevices)" :status="status" />
    </div>

    <dl class="grid grid-cols-2 gap-3 px-4 pb-4 sm:px-5 sm:pb-5 md:grid-cols-3">
      <Card :class="TILE_CLASS">
        <dt class="text-[0.8125rem] text-muted-foreground">Library</dt>
        <dd v-if="statusLoading"><Skeleton class="mt-1 h-6 w-24" /></dd>
        <template v-else-if="library">
          <dd class="text-xl font-semibold">{{ library.manga }}</dd>
          <dd class="text-[0.8125rem] text-muted-foreground">{{ library.rest }}</dd>
        </template>
        <template v-else>
          <dd class="text-xl font-semibold">Not counted yet</dd>
          <dd class="text-[0.8125rem] text-muted-foreground">Needs a sync from the latest app.</dd>
        </template>
      </Card>

      <Card :class="TILE_CLASS">
        <dt class="text-[0.8125rem] text-muted-foreground">Devices</dt>
        <dd v-if="devices.isLoading.value || statusLoading"><Skeleton class="mt-1 h-6 w-24" /></dd>
        <template v-else>
          <dd class="text-xl font-semibold">{{ countOf(shownDevices.length, "device", "devices") }}</dd>
          <dd v-if="summary" class="text-[0.8125rem] text-muted-foreground">{{ summary }}</dd>
        </template>
      </Card>

      <Card :class="cn(TILE_CLASS, 'col-span-2 md:col-span-1')">
        <dt class="text-[0.8125rem] text-muted-foreground">Server backup</dt>
        <dd v-if="statusLoading"><Skeleton class="mt-1 h-6 w-24" /></dd>
        <template v-else>
          <dd class="text-xl font-semibold">{{ backup.size }}</dd>
          <dd v-if="backup.savedAt || backup.next" class="text-[0.8125rem] text-muted-foreground">
            <template v-if="backup.savedAt">Saved <RelativeTime :value="backup.savedAt" /></template
            ><template v-if="backup.savedAt && backup.next"> · </template>{{ backup.next }}
          </dd>
        </template>
      </Card>
    </dl>

    <div v-if="notice" class="px-4 pb-4 sm:px-5">
      <Alert role="note" variant="attention">
        <AlertDescription>{{ notice }}</AlertDescription>
      </Alert>
    </div>

    <div class="grid @5xl:grid-cols-2">
      <KeyDevices
        :devices="shownDevices"
        :is-loading="devices.isLoading.value"
        :key-value="keyValue"
        :seq="status?.seq"
      />
      <KeyBackups class="@5xl:border-l" :fetched-at="fetchedAt" :key-value="keyValue" :status="status" />
    </div>
  </div>
</template>

<script lang="ts" setup>
import { computed } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { cn } from "@/lib/utils";
import { countOf } from "@/utils/count";
import { devicesQuery } from "@/api/syncQueries";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Card } from "@/components/ui/card";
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
  shownDeviceName,
  visibleDevices,
} from "./syncKeyModel";

const TILE_CLASS = "min-w-0 gap-0.5 bg-sidebar px-4 py-3.5";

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
