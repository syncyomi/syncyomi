<template>
  <section :aria-labelledby="headingId" class="min-w-0">
    <Card class="gap-0 py-0">
      <CardHeader class="gap-0.5 px-4 pt-4 pb-3">
        <h2 :id="headingId" class="text-[15px] font-semibold">Log files</h2>
        <CardDescription class="text-[13px]">
          Downloads hide API keys, tokens, passwords and notification addresses. Still check a file
          before you share it: the live view above and files read straight from disk are not filtered.
        </CardDescription>
        <CardDescription v-if="logPath" class="text-[13px]">
          Written to <span class="font-mono break-all">{{ logPath }}</span>
        </CardDescription>
        <CardDescription v-if="rotation" class="text-[13px]">{{ rotation }}</CardDescription>
      </CardHeader>

      <CardContent v-if="filesQuery.isLoading.value" aria-busy="true" class="flex flex-col gap-3 border-t px-4 py-3">
        <span class="sr-only">Loading log files</span>
        <Skeleton class="h-10 w-full" />
        <Skeleton class="h-10 w-full" />
      </CardContent>
      <CardContent v-else-if="filesQuery.isError.value" class="px-4 pb-4">
        <Alert>
          <AlertTitle class="line-clamp-none">Could not load the log files.</AlertTitle>
          <AlertDescription class="mt-2">
            <Button class="min-h-11 px-4" variant="outline" @click="filesQuery.refetch()">Try again</Button>
          </AlertDescription>
        </Alert>
      </CardContent>
      <p v-else-if="files.length === 0" class="border-t px-4 py-3 text-muted-foreground">
        {{ emptyText }}
      </p>
      <ul v-else>
        <Item
          v-for="file in files"
          :key="file.filename"
          as="li"
          class="flex-nowrap gap-x-4 rounded-none border-x-0 border-b-0 px-4 py-2.5"
          variant="outline"
        >
          <ItemContent class="min-w-0 gap-0">
            <ItemTitle class="font-mono text-[13px] font-normal break-all">{{ file.filename }}</ItemTitle>
            <ItemDescription class="line-clamp-none text-[13px]">
              {{ file.size }} · changed <RelativeTime :value="file.updated_at" />
            </ItemDescription>
          </ItemContent>
          <ItemActions>
            <Button
              :aria-label="`Download ${file.filename}`"
              class="min-h-11 px-3 text-link"
              variant="ghost"
              @click="download(file.filename)"
            >
              Download
            </Button>
          </ItemActions>
        </Item>
      </ul>
    </Card>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { APIClient } from "@/api/APIClient";
import { configQuery } from "@/api/configQueries";
import { baseUrl } from "@/utils";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader } from "@/components/ui/card";
import { Item, ItemActions, ItemContent, ItemDescription, ItemTitle } from "@/components/ui/item";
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
