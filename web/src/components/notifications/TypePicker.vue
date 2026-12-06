<template>
  <ul class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,180px),1fr))] gap-3">
    <li v-for="(type, index) in NOTIFICATION_TYPES" :key="type">
      <button
        :ref="(button) => index === 0 && rememberFirst(button)"
        class="flex min-h-[72px] w-full flex-col items-start gap-0.5 rounded-lg border border-border bg-card px-3.5 py-3 text-left transition-colors duration-150 hover:bg-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        data-type-option
        type="button"
        @click="emit('pick', type)"
      >
        <span class="font-semibold" data-type-label>{{ TYPE_DETAILS[type].label }}</span>
        <span class="text-[13px] text-muted-foreground">{{ TYPE_DETAILS[type].hint }}</span>
      </button>
    </li>
  </ul>
</template>

<script lang="ts" setup>
import { onMounted, type ComponentPublicInstance } from "vue";
import type { NotificationType } from "@/types/Notification";
import { focusElement } from "@/lib/focus";
import { NOTIFICATION_TYPES, TYPE_DETAILS } from "./notificationModel";

const props = withDefaults(defineProps<{ autofocus?: boolean }>(), { autofocus: false });
const emit = defineEmits<{ pick: [type: NotificationType] }>();

let firstOption: Element | null = null;

const rememberFirst = (button: Element | ComponentPublicInstance | null) => {
  firstOption = button instanceof Element ? button : null;
};

onMounted(() => {
  if (props.autofocus) focusElement(firstOption);
});
</script>
