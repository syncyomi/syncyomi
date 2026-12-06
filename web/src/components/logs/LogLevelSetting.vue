<template>
  <section
    :aria-labelledby="headingId"
    class="flex min-w-0 flex-col gap-2 rounded-lg border border-border bg-card p-4 text-card-foreground"
  >
    <h2 :id="headingId" class="text-[15px] font-semibold">How much to record</h2>
    <label class="text-[13px] text-muted-foreground" :for="selectId">Detail level</label>
    <Skeleton v-if="configResult.isLoading.value" class="h-11 w-full" />
    <div v-else-if="configResult.isError.value" class="flex flex-wrap items-center gap-3" role="alert">
      <p class="grow text-sm">Could not load the current level.</p>
      <Button class="min-h-11 px-4" variant="outline" @click="configResult.refetch()">Try again</Button>
    </div>
    <div v-else class="relative">
      <select
        :id="selectId"
        :aria-describedby="hintId"
        :aria-disabled="setLevel.isPending.value ? 'true' : undefined"
        class="peer min-h-11 w-full appearance-none rounded-md border border-input bg-background pr-10 pl-3 text-sm text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring aria-disabled:opacity-60"
        :value="selected"
        @change="onChange"
      >
        <option v-for="option in LEVELS" :key="option.value" :value="option.value">
          {{ option.label }}
        </option>
      </select>
      <ChevronDown
        class="pointer-events-none absolute top-1/2 right-3 size-4 -translate-y-1/2 text-muted-foreground peer-aria-disabled:opacity-60"
        aria-hidden="true"
      />
    </div>
    <span :id="hintId" class="text-[13px] text-muted-foreground">
      Use Debug while chasing a problem, Info otherwise. The choice is saved to config.toml.
    </span>
  </section>
</template>

<script lang="ts" setup>
import { computed, ref, useId, watch } from "vue";
import { useMutation, useQuery, useQueryClient } from "@tanstack/vue-query";
import { ChevronDown } from "@lucide/vue";
import { toast } from "vue-sonner";
import { APIClient } from "@/api/APIClient";
import { CONFIG_KEY, configQuery } from "@/api/configQueries";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";

const LEVELS = [
  { value: "TRACE", label: "Trace (everything)", name: "Trace" },
  { value: "DEBUG", label: "Debug (more detail)", name: "Debug" },
  { value: "INFO", label: "Info", name: "Info" },
  { value: "WARN", label: "Warnings and errors", name: "Warnings and errors" },
  { value: "ERROR", label: "Errors only", name: "Errors only" },
] as const;

type Level = (typeof LEVELS)[number]["value"];

const isLevel = (value: string): value is Level => LEVELS.some((level) => level.value === value);

const headingId = useId();
const selectId = useId();
const hintId = useId();
const queryClient = useQueryClient();

const configResult = useQuery(configQuery);

const savedLevel = computed(() => configResult.data.value?.log_level ?? "");
const selected = ref<string>(savedLevel.value);

watch(savedLevel, (level) => {
  selected.value = level;
});

const setLevel = useMutation({
  mutationFn: (level: Level) => APIClient.config.update({ log_level: level }),
  onSuccess: (_result, level) => {
    void queryClient.invalidateQueries({ queryKey: CONFIG_KEY });
    toast.success(`Log level set to ${LEVELS.find((option) => option.value === level)?.name}`);
  },
  onError: () => {
    selected.value = savedLevel.value;
    toast.error("Could not change the log level. Try again.");
  },
});

const onChange = (event: Event) => {
  const select = event.target instanceof HTMLSelectElement ? event.target : null;
  if (setLevel.isPending.value) {
    if (select) select.value = selected.value;
    return;
  }
  const value = select?.value ?? "";
  if (!isLevel(value)) return;
  selected.value = value;
  setLevel.mutate(value);
};
</script>
