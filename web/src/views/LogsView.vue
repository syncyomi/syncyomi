<template>
  <PageHeader
    description="What the server is doing, live. Useful when a sync fails or you report a bug."
    title="Logs"
  />
  <Logs />
  <LogsSettings />
</template>

<script lang="ts" setup>
import PageHeader from "@/components/shell/PageHeader.vue";
import Logs from "@/components/logs/Logs.vue";
import LogsSettings from "@/components/settings/LogsSettings.vue";
</script>
