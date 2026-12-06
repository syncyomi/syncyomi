<template>
  <ul class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,11.25rem),1fr))] gap-3">
    <li v-for="(type, index) in NOTIFICATION_TYPES" :key="type">
      <Item
        as-child
        class="min-h-18 w-full flex-col items-start gap-0.5 rounded-lg bg-card px-3.5 py-3 text-left hover:bg-accent"
        variant="outline"
      >
        <button
          :ref="(button) => index === 0 && rememberFirst(button)"
          data-type-option
          type="button"
          @click="emit('pick', type)"
        >
          <span class="font-semibold" data-type-label>{{ TYPE_DETAILS[type].label }}</span>
          <span class="text-[0.8125rem] text-muted-foreground">{{ TYPE_DETAILS[type].hint }}</span>
        </button>
      </Item>
    </li>
  </ul>
</template>

<script lang="ts" setup>
import { onMounted, type ComponentPublicInstance } from "vue";
import type { NotificationType } from "@/types/Notification";
import { focusElement } from "@/lib/focus";
import { Item } from "@/components/ui/item";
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
