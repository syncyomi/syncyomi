<template>
  <Badge :class="TONE_CLASSES[pill.tone]" data-health variant="secondary">{{ pill.label }}</Badge>
</template>

<script lang="ts" setup>
import { computed } from "vue";
import { Badge } from "@/components/ui/badge";
import { HEALTH_PILLS, type KeyHealth, type PillTone } from "./syncKeyModel";

const TONE_CLASSES = {
  good: "bg-green-100 text-green-800 dark:bg-[#0F2A1A] dark:text-green-300",
  active: "bg-blue-100 text-blue-800 dark:bg-blue-950 dark:text-blue-300",
  attention: "bg-amber-100 text-amber-900 dark:bg-[#2A1F08] dark:text-amber-300",
  neutral: "bg-secondary text-secondary-foreground",
} satisfies Record<PillTone, string>;

const props = defineProps<{ health: KeyHealth }>();

const pill = computed(() => HEALTH_PILLS[props.health]);
</script>
