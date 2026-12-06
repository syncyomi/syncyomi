<template>
  <div v-if="keysQuery.isLoading.value" aria-busy="true" class="flex flex-col gap-5">
    <span class="sr-only" role="status">Loading API keys</span>
    <div
      v-for="placeholder in 2"
      :key="placeholder"
      class="flex flex-col gap-3 rounded-lg border border-border bg-card p-5"
    >
      <Skeleton class="h-6 w-32" />
      <Skeleton class="h-4 w-64 max-w-full" />
    </div>
  </div>

  <div
    v-else-if="keysQuery.isError.value"
    class="flex flex-wrap items-center gap-4 rounded-lg border border-border bg-card p-5"
    role="alert"
  >
    <p class="grow">Could not load your API keys.</p>
    <Button class="min-h-11 px-4" variant="outline" @click="keysQuery.refetch()">Try again</Button>
  </div>

  <div
    v-else-if="keys.length === 0"
    class="flex flex-col gap-1 rounded-lg border border-dashed border-input p-8 text-center"
  >
    <h2 class="text-base font-semibold">No API keys yet</h2>
    <p class="text-muted-foreground">
      Create one with New API key, then add it in the app's sync settings.
    </p>
  </div>

  <ul v-else aria-label="API keys" class="flex flex-col gap-5">
    <li v-for="apiKey in keys" :key="apiKey.key">
      <KeyCard
        :ref="(card) => rememberCard(apiKey.key, card)"
        :api-key="apiKey"
        :expanded="expansion.get(apiKey.key) ?? false"
        @deleted="focusAfterRemoving(apiKey.key)"
        @update:expanded="expansion.set(apiKey.key, $event)"
      />
    </li>
  </ul>
</template>

<script lang="ts" setup>
import { computed, nextTick, reactive, watch, type ComponentPublicInstance } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { apiKeysQuery } from "@/api/syncQueries";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import KeyCard from "./KeyCard.vue";

type CardHandle = InstanceType<typeof KeyCard>;

const props = defineProps<{ focusKey?: string }>();
const emit = defineEmits<{ emptied: [] }>();

const keysQuery = useQuery(apiKeysQuery);
const keys = computed(() => keysQuery.data.value ?? []);
const expansion = reactive(new Map<string, boolean>());
const cards = new Map<string, CardHandle>();
let defaultsDecided = false;
let removedAt: number | null = null;
let revealedFor: string | null = null;

const isCardHandle = (value: unknown): value is CardHandle =>
  typeof value === "object" && value !== null && "focusHeading" in value;

const rememberCard = (key: string, card: Element | ComponentPublicInstance | null) => {
  if (isCardHandle(card)) cards.set(key, card);
  else cards.delete(key);
};

watch(
  keys,
  async (list) => {
    if (!defaultsDecided && keysQuery.isSuccess.value) {
      defaultsDecided = true;
      for (const apiKey of list) expansion.set(apiKey.key, list.length === 1);
    }
    if (removedAt === null) return;
    const index = removedAt;
    removedAt = null;
    await nextTick();
    if (list.length === 0) {
      emit("emptied");
      return;
    }
    const next = list[Math.min(index, list.length - 1)];
    if (next) cards.get(next.key)?.focusHeading();
  },
  { immediate: true },
);

watch(
  [keys, () => props.focusKey],
  async ([list, name]) => {
    if (!name || name === revealedFor || !keysQuery.isSuccess.value) return;
    const linked = list.filter((apiKey) => apiKey.name === name);
    const first = linked[0];
    if (!first) return;
    revealedFor = name;
    for (const apiKey of linked) expansion.set(apiKey.key, true);
    await nextTick();
    cards.get(first.key)?.revealHeading();
  },
  { immediate: true },
);

const focusAfterRemoving = (key: string) => {
  removedAt = keys.value.findIndex((apiKey) => apiKey.key === key);
};
</script>
