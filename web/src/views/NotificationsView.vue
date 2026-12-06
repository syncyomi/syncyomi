<template>
  <PageHeader
    ref="header"
    description="Get a message when a sync starts, finishes or fails."
    title="Notifications"
  />
  <NotificationList @emptied="header?.focusTitle()" />
</template>

<script lang="ts" setup>
import { useTemplateRef } from "vue";
import PageHeader from "@/components/shell/PageHeader.vue";
import NotificationList from "@/components/notifications/NotificationList.vue";

const header = useTemplateRef<InstanceType<typeof PageHeader>>("header");
</script>
