<template>
  <PageHeader
    description="What the server is doing, live. Useful when a sync fails or you report a bug."
    title="Logs"
  />
  <LiveLogViewer />
  <div class="flex flex-wrap items-start gap-4">
    <LogFiles class="flex-[2_1_420px]" />
    <LogLevelSetting class="flex-[1_1_260px]" />
  </div>
</template>

<script lang="ts" setup>
import PageHeader from "@/components/shell/PageHeader.vue";
import LiveLogViewer from "@/components/logs/LiveLogViewer.vue";
import LogFiles from "@/components/logs/LogFiles.vue";
import LogLevelSetting from "@/components/logs/LogLevelSetting.vue";
</script>
