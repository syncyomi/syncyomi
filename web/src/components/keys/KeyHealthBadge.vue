<template>
  <Badge :class="PILL_TONES[pill.tone]" data-health variant="secondary">{{ pill.label }}</Badge>
</template>

<script lang="ts" setup>
import { computed } from "vue";
import { Badge } from "@/components/ui/badge";
import { PILL_TONES } from "@/components/common/pillTones";
import { HEALTH_PILLS, type KeyHealth } from "./syncKeyModel";

const props = defineProps<{ health: KeyHealth }>();

const pill = computed(() => HEALTH_PILLS[props.health]);
</script>
