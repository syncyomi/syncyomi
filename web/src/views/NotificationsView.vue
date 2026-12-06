<template>
  <PageHeader
    description="Get a message when a sync starts, finishes or fails."
    title="Notifications"
  />
  <NotificationSettings />
</template>

<script lang="ts" setup>
import PageHeader from "@/components/shell/PageHeader.vue";
import NotificationSettings from "@/components/settings/NotificationSettings.vue";
</script>
