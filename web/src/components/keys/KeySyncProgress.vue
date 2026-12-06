<template>
  <div v-if="syncs.length > 0" class="flex flex-col gap-3 px-4 pb-4 sm:px-6 sm:pb-6">
    <SyncProgressPanel
      v-for="sync in syncs"
      :key="sync.device_id"
      :now="now"
      :seconds-left="secondsLeft(estimates.get(sync.device_id))"
      :sync="sync"
    />
  </div>
</template>

<script lang="ts" setup>
import SyncProgressPanel from "./SyncProgressPanel.vue";
import { secondsLeft, type EstimateState } from "./syncProgressModel";

defineProps<{
  syncs: readonly SyncProgress[];
  estimates: ReadonlyMap<string, EstimateState>;
  now: number;
}>();
</script>
