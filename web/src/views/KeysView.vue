<template>
  <PageHeader
    description="Devices that use the same key share one library."
    title="API keys"
  />
  <ApiKeySettings />
</template>

<script lang="ts" setup>
import PageHeader from "@/components/shell/PageHeader.vue";
import ApiKeySettings from "@/components/settings/ApiKeySettings.vue";
</script>
