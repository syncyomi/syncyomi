<template>
  <PageHeader
    description="Get a message when a sync starts, finishes or fails."
    title="Notifications"
  >
    <template #actions>
      <Button ref="addButton" class="min-h-11 px-4" @click="list?.startAdding()">
        Add notification
      </Button>
    </template>
  </PageHeader>
  <NotificationList ref="list" @emptied="focusElement(addButton?.$el)" />
</template>

<script lang="ts" setup>
import { useTemplateRef } from "vue";
import { focusElement } from "@/lib/focus";
import PageHeader from "@/components/shell/PageHeader.vue";
import NotificationList from "@/components/notifications/NotificationList.vue";
import { Button } from "@/components/ui/button";

const list = useTemplateRef<InstanceType<typeof NotificationList>>("list");
const addButton = useTemplateRef<InstanceType<typeof Button>>("addButton");
</script>
