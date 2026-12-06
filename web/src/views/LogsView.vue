<template>
  <PageHeader
    description="Live server output and log files."
    title="Logs"
  />
  <LiveLogViewer />
  <div class="flex flex-wrap items-start gap-4">
    <LogFiles class="flex-[2_1_26.25rem]" />
    <LogLevelSetting class="flex-[1_1_16.25rem]" />
  </div>
</template>

<script lang="ts" setup>
import PageHeader from "@/components/shell/PageHeader.vue";
import LiveLogViewer from "@/components/logs/LiveLogViewer.vue";
import LogFiles from "@/components/logs/LogFiles.vue";
import LogLevelSetting from "@/components/logs/LogLevelSetting.vue";
</script>
