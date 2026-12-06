<template>
  <section
    v-if="items.length"
    :aria-labelledby="titleId"
    :class="cn(tone.box, 'flex flex-col gap-2 rounded-lg px-4 py-3.5')"
  >
    <h2 :id="titleId" :class="cn(tone.heading, 'font-semibold')">{{ attentionTitle(items.length) }}</h2>
    <ul class="flex flex-col gap-1" role="list">
      <li
        v-for="item in items"
        :key="`${item.kind}:${item.apiKey.key}`"
        class="flex flex-wrap items-center gap-x-4 gap-y-1"
      >
        <span class="min-w-0 flex-[1_1_320px] break-words">
          {{ item.sentence.before }}<RelativeTime v-if="item.sentence.time" :value="item.sentence.time" />{{
            item.sentence.after
          }}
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
import { useId } from "vue";
import { RouterLink } from "vue-router";
import { cn } from "@/lib/utils";
import { CALLOUT_TONES } from "@/components/common/calloutTones";
import RelativeTime from "@/components/common/RelativeTime.vue";
import { attentionTitle, type AttentionItem } from "./overviewModel";

const tone = CALLOUT_TONES.attention;

defineProps<{ items: readonly AttentionItem[] }>();

const titleId = useId();
</script>
