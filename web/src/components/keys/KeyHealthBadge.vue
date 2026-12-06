<template>
  <Badge data-health :variant="pill.tone">{{ pill.label }}</Badge>
</template>

<script lang="ts" setup>
import { computed } from "vue";
import { Badge } from "@/components/ui/badge";
import { HEALTH_PILLS, type KeyHealth } from "./syncKeyModel";

const props = defineProps<{ health: KeyHealth }>();

const pill = computed(() => HEALTH_PILLS[props.health]);
</script>
