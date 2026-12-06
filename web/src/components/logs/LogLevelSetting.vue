<template>
  <section :aria-labelledby="headingId" class="min-w-0">
    <Card class="gap-0 py-0">
      <CardHeader class="px-4 pt-4">
        <h2 :id="headingId" class="text-[15px] font-semibold">
          How much to record
        </h2>
      </CardHeader>
      <CardContent class="px-4 pt-2 pb-4">
        <Field class="gap-2">
          <FieldLabel class="font-normal text-muted-foreground" :for="selectId"
            >Detail level</FieldLabel
          >
          <Skeleton v-if="configResult.isLoading.value" class="h-11 w-full" />
          <Alert v-else-if="configResult.isError.value">
            <AlertTitle class="line-clamp-none"
              >Could not load the current level.</AlertTitle
            >
            <AlertDescription class="mt-2">
              <Button
                class="min-h-11 px-4"
                variant="outline"
                @click="configResult.refetch()"
                >Try again</Button
              >
            </AlertDescription>
          </Alert>
          <Select
            v-else
            :model-value="selected"
            :open="menuOpen"
            @update:model-value="onChange"
            @update:open="onOpenChange"
          >
            <SelectTrigger
              :id="selectId"
              :aria-describedby="hintId"
              :aria-disabled="setLevel.isPending.value ? 'true' : undefined"
              class="w-full aria-disabled:opacity-60"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent class="motion-reduce:animate-none">
              <SelectItem
                v-for="option in LEVELS"
                :key="option.value"
                :value="option.value"
              >
                {{ option.label }}
              </SelectItem>
            </SelectContent>
          </Select>
          <FieldDescription :id="hintId">
            Use Debug while chasing a problem, Info otherwise. The choice is
            saved to config.toml.
          </FieldDescription>
        </Field>
      </CardContent>
    </Card>
  </section>
</template>

<script lang="ts" setup>
import { computed, ref, useId, watch } from "vue";
import { useMutation, useQuery, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { APIClient } from "@/api/APIClient";
import { CONFIG_KEY, configQuery } from "@/api/configQueries";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";

const LEVELS = [
  { value: "TRACE", label: "Trace (everything)", name: "Trace" },
  { value: "DEBUG", label: "Debug (more detail)", name: "Debug" },
  { value: "INFO", label: "Info", name: "Info" },
  { value: "WARN", label: "Warnings and errors", name: "Warnings and errors" },
  { value: "ERROR", label: "Errors only", name: "Errors only" },
] as const;

type Level = (typeof LEVELS)[number]["value"];

const isLevel = (value: string): value is Level =>
  LEVELS.some((level) => level.value === value);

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
    toast.success(
      `Log level set to ${LEVELS.find((option) => option.value === level)?.name}`,
    );
  },
  onError: () => {
    selected.value = savedLevel.value;
    toast.error("Could not change the log level. Try again.");
  },
});

const menuOpen = ref(false);

const onOpenChange = (open: boolean) => {
  menuOpen.value = open && !setLevel.isPending.value;
};

const onChange = (value: unknown) => {
  if (setLevel.isPending.value || value === selected.value) return;
  if (typeof value !== "string" || !isLevel(value)) return;
  selected.value = value;
  setLevel.mutate(value);
};
</script>
