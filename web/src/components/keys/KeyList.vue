<template>
  <div v-if="keysQuery.isLoading.value" aria-busy="true" class="flex flex-col gap-5">
    <span class="sr-only">Loading API keys</span>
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
        :api-key="apiKey"
        :expanded="isExpanded(apiKey.key)"
        @update:expanded="expansion.set(apiKey.key, $event)"
      />
    </li>
  </ul>
</template>

<script lang="ts" setup>
import { computed, reactive } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { APIClient } from "@/api/APIClient";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import KeyCard from "./KeyCard.vue";

const keysQuery = useQuery({
  queryKey: ["apiKeys"],
  queryFn: () => APIClient.apikeys.getAll(),
  retry: false,
  refetchOnWindowFocus: false,
});

const keys = computed(() => keysQuery.data.value ?? []);
const expansion = reactive(new Map<string, boolean>());

const isExpanded = (key: string): boolean => expansion.get(key) ?? keys.value.length === 1;
</script>
