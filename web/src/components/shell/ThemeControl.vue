<template>
  <fieldset class="flex flex-col gap-1.5">
    <legend class="mb-1.5 px-3 text-[13px] text-muted-foreground">Theme</legend>
    <div class="flex gap-1 rounded-md border border-sidebar-border p-1">
      <label v-for="option in OPTIONS" :key="option.value" class="flex-1">
        <input
          :checked="themeStore.preference === option.value"
          :value="option.value"
          class="peer sr-only"
          :name="groupName"
          type="radio"
          @change="themeStore.setPreference(option.value)"
        />
        <span
          class="flex min-h-9 cursor-pointer items-center justify-center rounded-sm px-2 text-[13px] font-medium text-muted-foreground transition-colors duration-150 peer-checked:bg-sidebar-accent peer-checked:font-semibold peer-checked:text-sidebar-accent-foreground peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ring hover:text-sidebar-accent-foreground"
        >
          {{ option.label }}
        </span>
      </label>
    </div>
  </fieldset>
</template>

<script lang="ts" setup>
import { useId } from "vue";
import { type ThemePreference, useThemeStore } from "@/store/themeStore";

const OPTIONS: readonly { value: ThemePreference; label: string }[] = [
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
  { value: "system", label: "System" },
];

const themeStore = useThemeStore();
const groupName = useId();
</script>
