<template>
  <fieldset class="flex flex-col gap-1.5">
    <legend :class="legendVisible ? 'mb-1.5 px-3 text-[13px] text-muted-foreground' : 'sr-only'">
      {{ legend }}
    </legend>
    <div :class="cn('flex gap-1 rounded-md border p-1', APPEARANCES[appearance].frame)">
      <label v-for="option in options" :key="option.value" class="flex-1">
        <input
          v-model="model"
          class="peer sr-only"
          :name="groupName"
          type="radio"
          :value="option.value"
        />
        <span
          :class="
            cn(
              'flex min-h-9 cursor-pointer items-center justify-center rounded-sm font-medium whitespace-nowrap text-muted-foreground transition-colors duration-150 peer-checked:font-semibold peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ring',
              APPEARANCES[appearance].segment,
            )
          "
        >
          {{ option.label }}
        </span>
      </label>
    </div>
  </fieldset>
</template>

<script lang="ts" setup generic="T extends string">
import { useId } from "vue";
import { cn } from "@/lib/utils";

type Appearance = "sidebar" | "toolbar";

const APPEARANCES = {
  sidebar: {
    frame: "border-sidebar-border",
    segment:
      "px-2 text-[13px] hover:text-sidebar-accent-foreground peer-checked:bg-sidebar-accent peer-checked:text-sidebar-accent-foreground",
  },
  toolbar: {
    frame: "border-input",
    segment:
      "px-3.5 text-sm hover:text-foreground peer-checked:bg-accent peer-checked:text-accent-foreground",
  },
} satisfies Record<Appearance, { frame: string; segment: string }>;

withDefaults(
  defineProps<{
    legend: string;
    options: readonly { value: T; label: string }[];
    legendVisible?: boolean;
    appearance?: Appearance;
  }>(),
  { legendVisible: false, appearance: "toolbar" },
);
const model = defineModel<T>({ required: true });

const groupName = useId();
</script>
