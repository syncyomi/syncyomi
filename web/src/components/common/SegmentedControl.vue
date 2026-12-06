<template>
  <fieldset class="flex flex-col gap-1.5">
    <legend class="sr-only">{{ legend }}</legend>
    <div class="flex gap-1 rounded-md border border-input p-1">
      <label v-for="option in options" :key="option.value" class="flex-1">
        <input
          v-model="model"
          class="peer sr-only"
          :name="groupName"
          type="radio"
          :value="option.value"
        />
        <span
          class="flex min-h-9 cursor-pointer items-center justify-center rounded-sm px-3.5 text-sm font-medium whitespace-nowrap text-muted-foreground transition-colors duration-150 peer-checked:bg-accent peer-checked:font-semibold peer-checked:text-accent-foreground peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ring hover:text-foreground"
        >
          {{ option.label }}
        </span>
      </label>
    </div>
  </fieldset>
</template>

<script lang="ts" setup generic="T extends string">
import { useId } from "vue";

defineProps<{
  legend: string;
  options: readonly { value: T; label: string }[];
}>();
const model = defineModel<T>({ required: true });

const groupName = useId();
</script>
