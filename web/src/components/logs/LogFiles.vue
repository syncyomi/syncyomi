<template>
  <section
    :aria-labelledby="headingId"
    class="flex min-w-0 flex-col rounded-lg border border-border bg-card text-card-foreground"
  >
    <div class="px-4 pt-4 pb-2">
      <h2 :id="headingId" class="text-[15px] font-semibold">Log files</h2>
      <p class="mt-0.5 text-[13px] text-muted-foreground">
        Downloads hide API keys, tokens, passwords and notification addresses. Still check a file
        before you share it: the live view above and files read straight from disk are not filtered.
      </p>
      <p v-if="logPath" class="mt-0.5 text-[13px] text-muted-foreground">
        Written to <span class="font-mono break-all">{{ logPath }}</span>
      </p>
      <p v-if="rotation" class="mt-0.5 text-[13px] text-muted-foreground">{{ rotation }}</p>
    </div>

    <div v-if="filesQuery.isLoading.value" aria-busy="true" class="flex flex-col gap-3 border-t border-border px-4 py-3">
      <span class="sr-only">Loading log files</span>
      <Skeleton class="h-10 w-full" />
      <Skeleton class="h-10 w-full" />
    </div>
    <div
      v-else-if="filesQuery.isError.value"
      class="flex flex-wrap items-center gap-3 border-t border-border px-4 py-3"
      role="alert"
    >
      <p class="grow">Could not load the log files.</p>
      <Button class="min-h-11 px-4" variant="outline" @click="filesQuery.refetch()">Try again</Button>
    </div>
    <p v-else-if="files.length === 0" class="border-t border-border px-4 py-3 text-muted-foreground">
      {{ emptyText }}
    </p>
    <ul v-else class="divide-y divide-border border-t border-border">
      <li
        v-for="file in files"
        :key="file.filename"
        class="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-2.5"
      >
        <span class="flex min-w-0 flex-[1_1_200px] flex-col">
          <span class="font-mono text-[13px] break-all">{{ file.filename }}</span>
          <span class="text-[13px] text-muted-foreground">
            {{ file.size }} · changed <RelativeTime :value="file.updated_at" />
          </span>
        </span>
        <Button
          :aria-label="`Download ${file.filename}`"
          class="min-h-11 px-3 text-primary"
          variant="ghost"
          @click="download(file.filename)"
        >
          Download
        </Button>
      </li>
    </ul>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { APIClient } from "@/api/APIClient";
import { configQuery } from "@/api/configQueries";
import { baseUrl } from "@/utils";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import RelativeTime from "@/components/common/RelativeTime.vue";

const headingId = useId();

const filesQuery = useQuery({
  queryKey: ["log-files"],
  queryFn: () => APIClient.logs.files(),
  retry: false,
  refetchOnWindowFocus: false,
});

const configResult = useQuery(configQuery);

const files = computed(() => filesQuery.data.value?.files ?? []);

const logPath = computed(() => configResult.data.value?.log_path ?? "");

const rotation = computed(() => {
  const current = configResult.data.value;
  if (!current?.log_path || !current.log_max_size) return "";
  const kept =
    current.log_max_backups > 0 ? `the last ${current.log_max_backups} are kept` : "older files are not kept";
  return `Files rotate at ${current.log_max_size} MB and ${kept}.`;
});

const emptyText = computed(() =>
  configResult.data.value && !configResult.data.value.log_path
    ? "The server is not writing log files. Set logPath in config.toml and restart to keep them."
    : "No log files yet.",
);

const download = async (filename: string) => {
  try {
    const response = await fetch(`${baseUrl()}api/logs/files/${encodeURIComponent(filename)}`);
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    const url = URL.createObjectURL(await response.blob());
    const link = document.createElement("a");
    link.href = url;
    link.download = filename;
    link.click();
    URL.revokeObjectURL(url);
  } catch {
    toast.error(`Could not download ${filename}. Try again.`);
  }
};
</script>
