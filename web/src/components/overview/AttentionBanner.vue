<template>
  <section v-if="items.length" :aria-labelledby="titleId">
    <Alert class="gap-y-2 py-3.5" role="none" variant="attention">
      <AlertTitle class="line-clamp-none">
        <h2 :id="titleId" class="font-semibold">{{ attentionTitle(attentionKeyCount(items)) }}</h2>
      </AlertTitle>
      <AlertDescription>
        <ul class="flex flex-col divide-y divide-callout-attention-border/60" role="list">
          <li
            v-for="item in items"
            :key="`${item.kind}:${item.apiKey.key}`"
            class="flex flex-wrap items-center gap-x-4 gap-y-1"
          >
            <span class="min-w-0 flex-[1_1_20rem] break-words">
              {{ item.sentence.before }}<RelativeTime v-if="item.sentence.time" :value="item.sentence.time" />{{
                item.sentence.after
              }}
            </span>
            <Button
              as-child
              class="h-auto min-h-11 min-w-0 justify-start px-0 text-left whitespace-normal wrap-anywhere underline"
              variant="link"
            >
              <RouterLink :to="{ name: 'Keys', query: { key: item.apiKey.name } }">
                Open {{ item.apiKey.name }}
              </RouterLink>
            </Button>
          </li>
        </ul>
      </AlertDescription>
    </Alert>
  </section>
</template>

<script lang="ts" setup>
import { useId } from "vue";
import { RouterLink } from "vue-router";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import RelativeTime from "@/components/common/RelativeTime.vue";
import { attentionKeyCount, attentionTitle, type AttentionItem } from "./overviewModel";

defineProps<{ items: readonly AttentionItem[] }>();

const titleId = useId();
</script>
