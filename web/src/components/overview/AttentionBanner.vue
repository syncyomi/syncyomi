<template>
  <section
    v-if="items.length"
    :aria-labelledby="titleId"
    class="flex flex-col gap-2 rounded-lg border border-amber-300 bg-amber-50 px-4 py-3.5 text-amber-900 dark:border-[#5B4A1A] dark:bg-[#1C1708] dark:text-amber-200"
  >
    <h2 :id="titleId" class="font-semibold text-amber-950 dark:text-amber-100">{{ title }}</h2>
    <ul class="flex flex-col gap-1">
      <li
        v-for="item in items"
        :key="`${item.kind}:${item.apiKey.key}`"
        class="flex flex-wrap items-center gap-x-4 gap-y-1"
      >
        <span class="min-w-0 flex-[1_1_320px] break-words">
          <template v-if="item.kind === 'failed'">
            The key "{{ item.apiKey.name }}" failed its last sync{{ item.at ? " " : ""
            }}<RelativeTime v-if="item.at" :value="item.at" />: {{ item.summary }}.
          </template>
          <template v-else>Could not load the status of the key "{{ item.apiKey.name }}". It will retry.</template>
        </span>
        <RouterLink
          class="inline-flex min-h-11 items-center rounded-sm font-medium underline underline-offset-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          :to="{ name: 'Keys', query: { key: item.apiKey.name } }"
        >
          Open {{ item.apiKey.name }}
        </RouterLink>
      </li>
    </ul>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { RouterLink } from "vue-router";
import RelativeTime from "@/components/common/RelativeTime.vue";
import { countOf } from "@/utils/count";
import type { AttentionItem } from "./overviewModel";

const props = defineProps<{ items: readonly AttentionItem[] }>();

const titleId = useId();
const title = computed(() =>
  props.items.length === 1 ? "1 thing needs a look." : `${countOf(props.items.length, "thing", "things")} need a look.`,
);
</script>
