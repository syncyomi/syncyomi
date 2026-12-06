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
    <FieldDescription :id="id">{{ advice }}</FieldDescription>
    <span class="sr-only" role="status">{{ announced }}</span>
  </div>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref, watch } from "vue";
import { MAX_STRENGTH_SCORE, passwordStrength } from "@/utils/passwordStrength";
import { strengthAdvice } from "@/domain/passwordRules";
import { FieldDescription } from "@/components/ui/field";

const FILLED = [
  "bg-red-700 dark:bg-red-400",
  "bg-red-700 dark:bg-red-400",
  "bg-amber-700 dark:bg-amber-500",
  "bg-blue-700 dark:bg-blue-400",
  "bg-green-700 dark:bg-green-400",
];

const props = defineProps<{ password: string; id: string }>();

const strength = computed(() => passwordStrength(props.password));
const advice = computed(() => strengthAdvice(strength.value.label));
const announced = ref("");

onMounted(() => {
  announced.value = advice.value;
});

watch(advice, (next) => {
  announced.value = next;
});
</script>
