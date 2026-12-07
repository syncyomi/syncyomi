<template>
  <div class="flex flex-col">
    <div v-if="health === 'failed' && status" class="px-4 pb-4 sm:px-6 sm:pb-6">
      <KeyFailurePanel :device="shownDeviceName(status.last_device, allDevices)" :status="status" />
    </div>

    <KeySyncProgress :estimates="estimates" :now="progressAt" :syncs="syncs" />

    <dl class="grid grid-cols-2 gap-3 px-4 pb-4 sm:px-6 sm:pb-6 md:grid-cols-3">
      <Card :class="TILE_CLASS">
        <dt class="text-sm text-muted-foreground">Library</dt>
        <dd v-if="statusLoading"><Skeleton class="mt-1 h-6 w-24" /></dd>
        <template v-else-if="library">
          <dd class="text-xl font-semibold tabular-nums">{{ library.manga }}</dd>
          <dd class="mt-0.5 text-sm text-muted-foreground">{{ library.rest }}</dd>
        </template>
        <template v-else>
          <dd class="text-xl font-semibold">Not counted yet</dd>
          <dd class="mt-0.5 text-sm text-muted-foreground">Needs a sync from the latest app.</dd>
        </template>
      </Card>

      <Card :class="TILE_CLASS">
        <dt class="text-sm text-muted-foreground">Devices</dt>
        <dd v-if="devices.isLoading.value || statusLoading"><Skeleton class="mt-1 h-6 w-24" /></dd>
        <template v-else>
          <dd class="text-xl font-semibold tabular-nums">{{ countOf(shownDevices.length, "device", "devices") }}</dd>
          <dd v-if="summary" class="mt-0.5 text-sm text-muted-foreground">{{ summary }}</dd>
        </template>
      </Card>

      <Card :class="cn(TILE_CLASS, 'col-span-2 md:col-span-1')">
        <dt class="text-sm text-muted-foreground">Server backup</dt>
        <dd v-if="statusLoading"><Skeleton class="mt-1 h-6 w-24" /></dd>
        <template v-else>
          <dd class="text-xl font-semibold tabular-nums">{{ backup.size }}</dd>
          <dd v-if="backup.savedAt || backup.next" class="mt-0.5 text-sm text-muted-foreground">
            <template v-if="backup.savedAt">Saved <RelativeTime :value="backup.savedAt" /></template
            ><template v-if="backup.savedAt && backup.next"> · </template>{{ backup.next }}
          </dd>
          <dd v-if="progress !== null" class="mt-1.5">
            <Progress aria-label="Time until the next backup" :model-value="Math.round(progress * 100)" />
          </dd>
        </template>
      </Card>
    </dl>

    <div v-if="notice" class="px-4 pb-4 sm:px-6 sm:pb-6">
      <Alert role="note" variant="attention">
        <AlertDescription>{{ notice }}</AlertDescription>
      </Alert>
    </div>

    <KeyDevices
      :devices="shownDevices"
      :is-loading="devices.isLoading.value"
      :key-value="keyValue"
      :seq="status?.seq"
      :syncing-device-ids="syncingDeviceIds"
    />
    <KeyBackups :fetched-at="fetchedAt" :key-value="keyValue" :status="status" />
    <KeySyncHistory :devices="allDevices" :fetched-at="fetchedAt" :key-value="keyValue" :status="status" />
    <p class="sr-only" role="status">{{ announcement }}</p>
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
import { Progress } from "@/components/ui/progress";
import { Skeleton } from "@/components/ui/skeleton";
import KeyBackups from "./KeyBackups.vue";
import KeyDevices from "./KeyDevices.vue";
import KeyFailurePanel from "./KeyFailurePanel.vue";
import KeySyncHistory from "./KeySyncHistory.vue";
import KeySyncProgress from "./KeySyncProgress.vue";
import RelativeTime from "@/components/common/RelativeTime.vue";
import { useKeyStatus } from "./useKeyStatus";
import { useSyncProgress } from "./useSyncProgress";
import {
  backupSchedule,
  backupTile,
  deviceSummary,
  libraryCounts,
  nextBackupProgress,
  olderMethodNotice,
  shownDeviceName,
  visibleDevices,
} from "./syncKeyModel";

const TILE_CLASS = "min-w-0 gap-1 p-4";

const props = defineProps<{ keyValue: string }>();

const { status, health, isLoading: statusLoading, fetchedAt } = useKeyStatus(props.keyValue);
const devices = useQuery(devicesQuery(props.keyValue));
const { syncs, estimates, fetchedAt: progressAt, announcement } = useSyncProgress(props.keyValue, status);
const syncingDeviceIds = computed(() => new Set(syncs.value.map((sync) => sync.device_id)));

const allDevices = computed(() => devices.data.value ?? []);
const shownDevices = computed(() => visibleDevices(allDevices.value));
const library = computed(() => libraryCounts(status.value));
const summary = computed(() => deviceSummary(shownDevices.value, status.value?.seq));
const backup = computed(() => backupTile(status.value, backupSchedule(status.value, fetchedAt.value)));
const progress = computed(() => nextBackupProgress(status.value, fetchedAt.value));
const notice = computed(() => olderMethodNotice(status.value, allDevices.value));
</script>
