<template>
  <time :datetime="value" :title="simplifyDate(value)">{{ relativeDate(value) }}</time>
</template>

<script lang="ts" setup>
import { relativeDate, simplifyDate } from "@/utils";

defineProps<{ value: string }>();
</script>
