<template>
  <div class="flex flex-col gap-1.5">
    <div aria-hidden="true" class="flex gap-1">
      <span
        v-for="bar in MAX_STRENGTH_SCORE"
        :key="bar"
        :class="bar <= strength.score ? FILLED[strength.score] : 'bg-input'"
        class="h-1 flex-1 rounded-full"
      />
    </div>
    <span :id="id" class="text-[13px] text-muted-foreground">{{ strengthAdvice(strength.label) }}</span>
  </div>
</template>

<script lang="ts" setup>
import { computed } from "vue";
import { MAX_STRENGTH_SCORE, passwordStrength } from "@/utils/passwordStrength";
import { strengthAdvice } from "@/domain/passwordRules";

const FILLED = [
  "bg-red-600",
  "bg-red-600",
  "bg-amber-500",
  "bg-blue-500",
  "bg-green-600 dark:bg-green-400",
];

const props = defineProps<{ password: string; id: string }>();

const strength = computed(() => passwordStrength(props.password));
</script>
