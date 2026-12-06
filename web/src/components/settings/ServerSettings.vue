<template>
  <section
    :aria-labelledby="headingId"
    class="flex flex-col rounded-lg border border-border bg-card text-card-foreground"
  >
    <div class="px-4 pt-4 pb-3 sm:px-5">
      <h2 :id="headingId" class="text-base font-semibold">Server</h2>
    </div>

    <div v-if="configResult.isLoading.value" aria-busy="true" class="flex flex-col gap-3 border-t border-border px-4 py-3 sm:px-5">
      <span class="sr-only">Loading server details</span>
      <Skeleton class="h-5 w-48" />
      <Skeleton class="h-5 w-64 max-w-full" />
    </div>

    <div
      v-else-if="configResult.isError.value || !config"
      class="flex flex-wrap items-center gap-3 border-t border-border px-4 py-3 sm:px-5"
      role="alert"
    >
      <p class="grow">Could not load the server details.</p>
      <Button class="min-h-11 px-4" variant="outline" @click="configResult.refetch()">Try again</Button>
    </div>

    <template v-else>
      <dl class="flex flex-col">
        <div v-for="item in rows" :key="item.kind" :class="ROW_CLASS">
          <dt class="flex-[0_0_160px] text-muted-foreground">{{ item.label }}</dt>
          <dd class="flex min-w-0 flex-[1_1_240px] flex-wrap items-center gap-x-2 gap-y-1 break-words">
            <span :class="item.monospace && 'font-mono text-[13px]'">{{ item.value }}</span>
            <a
              v-if="item.kind === 'version' && release"
              class="rounded-full bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-900 underline-offset-2 hover:underline dark:bg-[#2A1F08] dark:text-amber-300"
              :href="release.url"
              rel="noopener noreferrer"
              target="_blank"
            >
              {{ release.name }} available<span class="sr-only"> (opens in a new tab)</span>
            </a>
            <span v-if="item.extra" class="font-mono text-[13px] text-muted-foreground">{{ item.extra }}</span>
          </dd>
        </div>
      </dl>
      <p class="border-t border-border px-4 py-3 text-[13px] text-muted-foreground sm:px-5">
        The address is set in <span class="font-mono">config.toml</span>. Restart the server after
        changing it.
      </p>
      <div class="flex items-center gap-4 border-t border-border px-4 py-2 sm:px-5">
        <span class="flex min-w-0 flex-1 flex-col">
          <Label :for="switchId" class="text-base leading-normal">Check for updates</Label>
          <span :id="switchHintId" class="text-[13px] text-muted-foreground">
            Shows a note here when a new version is out.
          </span>
        </span>
        <span class="flex min-h-11 items-center">
          <Switch
            :id="switchId"
            :aria-describedby="switchHintId"
            class="h-6 w-11 [&_[data-slot=switch-thumb]]:size-5"
            :model-value="config.check_for_updates"
            @update:model-value="setChecks.mutate(Boolean($event))"
          />
        </span>
      </div>
    </template>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { useMutation, useQuery, useQueryClient } from "@tanstack/vue-query";
import { format, isValid } from "date-fns";
import { toast } from "vue-sonner";
import { APIClient } from "@/api/APIClient";
import { CONFIG_KEY, configQuery } from "@/api/configQueries";
import { displayVersion, isDevelopmentVersion, releasePageUrl } from "@/utils/version";
import type { GithubRelease } from "@/types/Update";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";

const UPDATES_KEY = ["updates"] as const;
const ROW_CLASS = "flex flex-wrap gap-x-4 gap-y-1 border-t border-border px-4 py-3 sm:px-5";
const SHORT_COMMIT = 7;

const headingId = useId();
const switchId = useId();
const switchHintId = useId();
const queryClient = useQueryClient();

const configResult = useQuery(configQuery);
const config = computed(() => configResult.data.value);

const updates = useQuery({
  queryKey: UPDATES_KEY,
  enabled: computed(() => !!config.value && !isDevelopmentVersion(config.value.version)),
  queryFn: () => APIClient.updates.getLatestRelease(),
  retry: false,
  refetchOnWindowFocus: false,
});

const isRelease = (value: unknown): value is GithubRelease =>
  typeof value === "object" &&
  value !== null &&
  "html_url" in value &&
  typeof value.html_url === "string" &&
  value.html_url !== "";

const release = computed(() => {
  const latest = updates.data.value;
  if (!isRelease(latest)) return null;
  const url = releasePageUrl(latest.html_url);
  return url ? { name: latest.tag_name || latest.name, url } : null;
});

const builtOn = computed(() => {
  const date = config.value?.date ? new Date(config.value.date) : null;
  return date && isValid(date) ? format(date, "d MMMM yyyy") : "Development build";
});

interface ServerRow {
  readonly kind: "version" | "built" | "address";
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
