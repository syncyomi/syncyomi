<template>
  <SegmentedControl
    appearance="sidebar"
    legend="Theme"
    legend-visible
    :model-value="themeStore.preference"
    :options="OPTIONS"
    @update:model-value="themeStore.setPreference"
  />
</template>

<script lang="ts" setup>
import { type ThemePreference, useThemeStore } from "@/store/themeStore";
import SegmentedControl from "@/components/common/SegmentedControl.vue";

const OPTIONS: readonly { value: ThemePreference; label: string }[] = [
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
  { value: "system", label: "System" },
];

const themeStore = useThemeStore();
</script>
