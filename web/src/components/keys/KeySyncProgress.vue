<template>
  <div :class="cn(syncs.length > 0 && 'flex flex-col gap-3 px-4 pb-4 sm:px-6 sm:pb-6')">
    <SyncProgressPanel
      v-for="sync in syncs"
      :key="sync.device_id"
      :now="now"
      :seconds-left="secondsLeft(estimates.get(sync.device_id))"
      :sync="sync"
    />
    <p aria-live="polite" class="sr-only" data-sync-announcement>{{ announcement }}</p>
  </div>
</template>

<script lang="ts" setup>
import { computed } from "vue";
import { cn } from "@/lib/utils";
import SyncProgressPanel from "./SyncProgressPanel.vue";
import { secondsLeft, stageAnnouncement, type EstimateState } from "./syncProgressModel";

const props = defineProps<{
  syncs: readonly SyncProgress[];
  estimates: ReadonlyMap<string, EstimateState>;
  now: number;
}>();

const announcement = computed(() => stageAnnouncement(props.syncs));
</script>
