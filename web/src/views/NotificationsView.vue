<template>
  <PageHeader
    description="Get a message when a sync starts, finishes or fails."
    title="Notifications"
  >
    <template #actions>
      <Button class="min-h-11 px-4" @click="list?.startAdding()">Add notification</Button>
    </template>
  </PageHeader>
  <NotificationList ref="list" />
</template>

<script lang="ts" setup>
import { useTemplateRef } from "vue";
import PageHeader from "@/components/shell/PageHeader.vue";
import NotificationList from "@/components/notifications/NotificationList.vue";
import { Button } from "@/components/ui/button";

const list = useTemplateRef<InstanceType<typeof NotificationList>>("list");
</script>
