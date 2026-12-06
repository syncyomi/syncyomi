<template>
  <div class="flex flex-col gap-3">
    <div v-for="group in groups" :key="group.type" class="flex flex-col">
      <component
        :is="`h${headingLevel}`"
        :class="GROUP_HEADING_CLASSES[group.type]"
        class="text-[0.8125rem] font-semibold"
      >
        {{ group.label }}
      </component>
      <EntryList :entries="group.entries" :layout="layout" />
    </div>
  </div>
</template>

<script lang="ts" setup>
import { computed } from "vue";
import type { ChangelogEntry } from "@/types/Changelog";
import EntryList from "./EntryList.vue";
import { entryGroups, type VisibleChangeType } from "./changelogModel";

const GROUP_HEADING_CLASSES = {
  feature: "text-green-800 dark:text-green-300",
  fix: "text-amber-800 dark:text-amber-300",
  docs: "text-zinc-700 dark:text-zinc-300",
} satisfies Record<VisibleChangeType, string>;

const props = withDefaults(
  defineProps<{
    entries: readonly ChangelogEntry[];
    layout?: "inline" | "stacked";
    headingLevel?: 3 | 4;
  }>(),
  { layout: "inline", headingLevel: 3 },
);

const groups = computed(() => entryGroups(props.entries));
</script>
