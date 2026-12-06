<template>
  <section :aria-labelledby="headingId">
    <Card class="gap-0 py-0">
      <CardHeader class="gap-0 px-4 pt-4 pb-3 sm:px-5">
        <h2 :id="headingId" class="text-base font-semibold">Server</h2>
      </CardHeader>

      <CardContent
        v-if="configResult.isLoading.value"
        aria-busy="true"
        class="flex flex-col gap-3 border-t px-4 py-3 sm:px-5"
      >
        <span class="sr-only">Loading server details</span>
        <Skeleton class="h-5 w-48" />
        <Skeleton class="h-5 w-64 max-w-full" />
      </CardContent>

      <CardContent v-else-if="configResult.isError.value || !config" class="px-4 pb-4 sm:px-5">
        <LoadError message="Could not load the server details." @retry="configResult.refetch()" />
      </CardContent>

      <template v-else>
        <dl class="flex flex-col">
          <div v-for="item in rows" :key="item.kind" :class="ROW_CLASS">
            <dt class="flex-[0_0_10rem] text-muted-foreground">{{ item.label }}</dt>
            <dd class="flex min-w-0 flex-[1_1_15rem] flex-wrap items-center gap-x-2 gap-y-1 break-words">
              <span :class="item.monospace && 'font-mono text-[0.8125rem]'">{{ item.value }}</span>
              <Badge
                v-if="item.kind === 'version' && release"
                as-child
                class="min-h-6 underline-offset-2 hover:underline"
                variant="attention"
              >
                <RouterLink :to="{ name: 'WhatsNew' }">
                  {{ displayVersion(normalizeVersion(release.tag_name)) }} available
                </RouterLink>
              </Badge>
              <span v-if="item.extra" class="font-mono text-[0.8125rem] text-muted-foreground">{{ item.extra }}</span>
            </dd>
          </div>
        </dl>
        <CardContent class="border-t px-4 py-3 sm:px-5">
          <CardDescription class="text-[0.8125rem]">
            Set in <code class="font-mono">config.toml</code>. Restart the server after changing them.
          </CardDescription>
        </CardContent>
        <CardContent class="border-t px-4 py-2 sm:px-5">
          <Field class="gap-4 has-[>[data-slot=field-content]]:items-center" orientation="horizontal">
            <FieldContent class="gap-0">
              <FieldLabel :for="switchId" class="text-base leading-normal">Check for updates</FieldLabel>
              <FieldDescription :id="switchHintId" class="text-[0.8125rem]">
                Checks GitHub for new releases.
              </FieldDescription>
            </FieldContent>
            <Switch
              :id="switchId"
              :aria-describedby="switchHintId"
              :model-value="config.check_for_updates"
              @update:model-value="setChecks.mutate(Boolean($event))"
            />
          </Field>
        </CardContent>
      </template>
    </Card>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { RouterLink } from "vue-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/vue-query";
import { format, isValid } from "date-fns";
import { toast } from "vue-sonner";
import { APIClient } from "@/api/APIClient";
import { CONFIG_KEY, configQuery } from "@/api/configQueries";
import { UPDATES_KEY, useAvailableRelease } from "@/api/updateQueries";
import { displayVersion, normalizeVersion } from "@/utils/version";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader } from "@/components/ui/card";
import { Field, FieldContent, FieldDescription, FieldLabel } from "@/components/ui/field";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import LoadError from "@/components/common/LoadError.vue";

const ROW_CLASS = "flex flex-wrap gap-x-4 gap-y-1 border-t px-4 py-3 sm:px-5";
const SHORT_COMMIT = 7;

const headingId = useId();
const switchId = useId();
const switchHintId = useId();
const queryClient = useQueryClient();

const configResult = useQuery(configQuery);
const config = computed(() => configResult.data.value);

const release = useAvailableRelease();

const builtOn = computed(() => {
  const date = config.value?.date ? new Date(config.value.date) : null;
  return date && isValid(date) ? format(date, "d MMMM yyyy") : "Development build";
});

interface ServerRow {
  readonly kind: "version" | "built" | "address" | "database" | "public-url";
  readonly label: string;
  readonly value: string;
  readonly monospace: boolean;
  readonly extra: string;
}

const rows = computed((): ServerRow[] => {
  const current = config.value;
  if (!current) return [];
  const commit = current.commit ? current.commit.slice(0, SHORT_COMMIT) : "";
  return [
    { kind: "version", label: "Version", value: displayVersion(current.version || "dev"), monospace: false, extra: "" },
    { kind: "built", label: "Built", value: builtOn.value, monospace: false, extra: commit ? `· ${commit}` : "" },
    {
      kind: "address",
      label: "Address",
      value: `${current.host}:${current.port} ${current.base_url}`,
      monospace: true,
      extra: "",
    },
    {
      kind: "database",
      label: "Database",
      value: current.database_type === "postgres" ? "PostgreSQL" : "SQLite",
      monospace: false,
      extra: "",
    },
    {
      kind: "public-url",
      label: "Public URL",
      value: current.public_url || "Not set",
      monospace: Boolean(current.public_url),
      extra: "",
    },
  ];
});

const checkNow = useMutation({
  mutationFn: () => APIClient.updates.check(),
  onSuccess: () => {
    void queryClient.invalidateQueries({ queryKey: UPDATES_KEY });
  },
});

const setChecks = useMutation({
  scope: { id: "check-for-updates" },
  mutationFn: (enabled: boolean) => APIClient.config.update({ check_for_updates: enabled }),
  onMutate: async (enabled: boolean) => {
    await queryClient.cancelQueries({ queryKey: CONFIG_KEY });
    const previous = queryClient.getQueryData<Config>(CONFIG_KEY);
    if (previous) queryClient.setQueryData<Config>(CONFIG_KEY, { ...previous, check_for_updates: enabled });
    return { previous };
  },
  onError: (_error, _enabled, context) => {
    if (context?.previous) queryClient.setQueryData(CONFIG_KEY, context.previous);
    toast.error("Could not change the update setting. Try again.");
  },
  onSuccess: () => {
    checkNow.mutate();
  },
  onSettled: () => {
    void queryClient.invalidateQueries({ queryKey: CONFIG_KEY });
  },
});
</script>
