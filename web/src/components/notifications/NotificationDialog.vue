<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
      <DialogHeader>
        <DialogTitle class="pr-8 break-words">{{ title }}</DialogTitle>
        <DialogDescription>{{ description }}</DialogDescription>
      </DialogHeader>
      <TypePicker v-if="!activeType" autofocus @pick="chosenType = $event" />
      <NotificationForm
        v-else
        :key="`${notification?.id ?? 'new'}-${activeType}`"
        :initial="initialDraft"
        :mode="notification ? 'edit' : 'create'"
        @change-type="chosenType = null"
        @deleted="emit('deleted')"
        @done="open = false"
      />
    </DialogContent>
  </Dialog>
</template>

<script lang="ts" setup>
import { computed, ref, watch } from "vue";
import type { Notification, NotificationType } from "@/types/Notification";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import NotificationForm from "./NotificationForm.vue";
import TypePicker from "./TypePicker.vue";
import { draftFrom, emptyDraft, typeLabel } from "./notificationModel";

const props = defineProps<{ notification?: Notification; type?: NotificationType }>();
const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ deleted: [] }>();

const chosenType = ref<NotificationType | null>(props.type ?? null);

watch(open, (isOpen) => {
  if (isOpen) chosenType.value = props.type ?? null;
});

const activeType = computed<NotificationType | null>(
  () => props.notification?.type ?? chosenType.value,
);

const initialDraft = computed(() =>
  props.notification ? draftFrom(props.notification) : emptyDraft(activeType.value ?? "WEBHOOK"),
);

const title = computed(() => {
  if (props.notification) return `Edit ${props.notification.name}`;
  return activeType.value ? `New ${typeLabel(activeType.value)} notification` : "Add a notification";
});

const description = computed(() =>
  activeType.value
    ? `Messages go to ${typeLabel(activeType.value)} when one of the chosen events happens.`
    : "Pick where the messages should go.",
);
</script>
