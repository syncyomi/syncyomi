<template>
  <span aria-hidden="true" :class="cn(BASE_CLASS, STATE_CLASSES[state])">
    <CheckIcon v-if="state === 'done'" class="size-4" />
    <template v-else>{{ step }}</template>
  </span>
</template>

<script lang="ts" setup>
import { CheckIcon } from "@lucide/vue";
import { cn } from "@/lib/utils";

type StepState = "done" | "current" | "upcoming" | "plain";

const BASE_CLASS = "inline-flex size-7 shrink-0 items-center justify-center rounded-full text-[0.8125rem] font-semibold";
const STATE_CLASSES = {
  done: "bg-callout-good text-callout-good-foreground",
  current: "bg-primary text-primary-foreground",
  upcoming: "bg-secondary text-muted-foreground",
  plain: "bg-secondary text-secondary-foreground",
} as const satisfies Record<StepState, string>;

defineProps<{ step: number; state: StepState }>();
</script>
