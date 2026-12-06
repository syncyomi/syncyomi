<template>
  <ul class="flex flex-col divide-y divide-border">
    <li
      v-for="(entry, index) in entries"
      :key="index"
      :class="
        layout === 'inline'
          ? 'flex flex-wrap items-center gap-x-4 gap-y-0.5 py-1'
          : 'flex flex-col gap-0.5 py-1.5'
      "
    >
      <EntryText :class="layout === 'inline' && 'min-w-0 flex-[1_1_20rem] py-1'" :text="entry.text" />
      <EntryCredit v-if="entry.author || hasPullRequest(entry.pr)" :entry="entry" />
    </li>
  </ul>
</template>

<script lang="ts" setup>
import type { ChangelogEntry } from "@/types/Changelog";
import EntryCredit from "./EntryCredit.vue";
import EntryText from "./EntryText.vue";
import { hasPullRequest } from "./changelogModel";

withDefaults(
  defineProps<{ entries: readonly ChangelogEntry[]; layout?: "inline" | "stacked" }>(),
  { layout: "inline" },
);
</script>
