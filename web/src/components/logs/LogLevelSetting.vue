<template>
  <section
    :aria-labelledby="headingId"
    class="flex min-w-0 flex-col gap-2 rounded-lg border border-border bg-card p-4 text-card-foreground"
  >
    <h2 :id="headingId" class="text-[15px] font-semibold">How much to record</h2>
    <label class="text-[13px] text-muted-foreground" :for="selectId">Detail level</label>
    <Skeleton v-if="configQuery.isLoading.value" class="h-11 w-full" />
    <select
      v-else
      :id="selectId"
      :aria-describedby="hintId"
      class="min-h-11 w-full rounded-md border border-input bg-background px-3 text-sm text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:opacity-60"
      :disabled="setLevel.isPending.value"
      :value="selected"
      @change="onChange"
    >
      <option v-for="option in LEVELS" :key="option.value" :value="option.value">
        {{ option.label }}
      </option>
    </select>
    <span :id="hintId" class="text-[13px] text-muted-foreground">
      Use Debug while chasing a problem, Info otherwise. The choice is saved to config.toml.
    </span>
  </section>
</template>

<script lang="ts" setup>
import { computed, ref, useId, watch } from "vue";
import { useMutation, useQuery, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { APIClient } from "@/api/APIClient";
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

const configQuery = useQuery({
  queryKey: ["config"],
  queryFn: () => APIClient.config.get(),
  retry: false,
  refetchOnWindowFocus: false,
});

const savedLevel = computed(() => configQuery.data.value?.log_level ?? "");
const selected = ref<string>(savedLevel.value);

watch(savedLevel, (level) => {
  selected.value = level;
});

const setLevel = useMutation({
  mutationFn: (level: Level) => APIClient.config.update({ log_level: level }),
  onSuccess: (_result, level) => {
    void queryClient.invalidateQueries({ queryKey: ["config"] });
    toast.success(`Log level set to ${LEVELS.find((option) => option.value === level)?.name}`);
  },
  onError: () => {
    selected.value = savedLevel.value;
    toast.error("Could not change the log level. Try again.");
  },
});

const onChange = (event: Event) => {
  const value = event.target instanceof HTMLSelectElement ? event.target.value : "";
  if (!isLevel(value)) return;
  selected.value = value;
  setLevel.mutate(value);
};
</script>
