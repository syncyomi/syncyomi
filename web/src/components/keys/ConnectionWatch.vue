<template>
  <div>
    <div
      v-if="connection.kind === 'connected'"
      class="flex items-center gap-3 rounded-lg border border-green-300 bg-green-50 px-3.5 py-3 dark:border-green-900 dark:bg-[#0F2A1A]"
      data-connection="connected"
    >
      <CheckIcon aria-hidden="true" class="size-4.5 shrink-0 text-green-700 dark:text-green-300" />
      <div class="flex min-w-0 flex-1 flex-col">
        <span class="font-medium break-words text-green-900 dark:text-green-100">{{ connectedTitle }}</span>
        <span class="text-[13px] text-green-800 dark:text-green-300">{{ connectedDetail }}</span>
      </div>
    </div>

    <div
      v-else-if="connection.kind === 'failed'"
      class="flex flex-col gap-0.5 rounded-lg border border-amber-300 bg-amber-50 px-3.5 py-3 text-amber-900 dark:border-[#5B4A1A] dark:bg-[#1C1708] dark:text-amber-200"
      data-connection="failed"
    >
      <span class="font-medium break-words text-amber-950 dark:text-amber-100">{{ failedTitle }}</span>
      <span class="text-[13px] break-words">{{ connection.explanation.title }}</span>
    </div>

    <div
      v-else-if="timedOut"
      class="flex flex-wrap items-center gap-3 rounded-lg border border-dashed border-input px-3.5 py-3"
      data-connection="timed-out"
    >
      <span class="min-w-0 flex-[1_1_240px]">{{ TIMED_OUT_TEXT }}</span>
      <Button class="min-h-11 px-3.5" type="button" variant="outline" @click="keepWaiting">
        Keep waiting
      </Button>
    </div>

    <div
      v-else
      class="flex items-center gap-3 rounded-lg border border-dashed border-input px-3.5 py-3"
      data-connection="waiting"
    >
      <span
        aria-hidden="true"
        class="size-4 shrink-0 rounded-full border-2 border-secondary border-t-link motion-safe:animate-spin"
      />
      <div class="flex min-w-0 flex-1 flex-col">
        <span class="font-medium">Waiting for the device…</span>
        <span class="text-[13px] text-muted-foreground">Nothing yet. You can leave this open.</span>
      </div>
    </div>

    <p class="sr-only" role="status">{{ announcement }}</p>
  </div>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { CheckIcon } from "@lucide/vue";
import { devicesQuery, statusQuery } from "@/api/syncQueries";
import { Button } from "@/components/ui/button";
import { connectBaseline, detectConnection, type ConnectBaseline, type Connection } from "./connectModel";
import { countOf } from "@/utils/count";

const POLL_MS = 3_000;
const GIVE_UP_MS = 10 * 60_000;
const TIMED_OUT_TEXT = "Still waiting. Check the address and key in the app, then tap Sync now.";
const WAITING: Connection = { kind: "waiting" };

const props = defineProps<{ apiKey: APIKey }>();

const polling = ref(true);
const timedOut = ref(false);
const baseline = ref<ConnectBaseline | null>(null);
let giveUpTimer: ReturnType<typeof setTimeout> | undefined;

const pollInterval = computed(() => (polling.value ? POLL_MS : false));
const devices = useQuery({ ...devicesQuery(props.apiKey.key), refetchInterval: pollInterval });
const status = useQuery({ ...statusQuery(props.apiKey.key), refetchInterval: pollInterval });

watch(
  () => [devices.isFetchedAfterMount.value && devices.isSuccess.value, status.isFetchedAfterMount.value && status.isSuccess.value],
  ([devicesFresh, statusFresh]) => {
    if (baseline.value || !devicesFresh || !statusFresh) return;
    baseline.value = connectBaseline(devices.data.value ?? [], status.data.value);
  },
  { immediate: true },
);

const connection = computed<Connection>(() =>
  baseline.value
    ? detectConnection(baseline.value, devices.data.value ?? [], status.data.value)
    : WAITING,
);

const deviceLabel = computed(() =>
  connection.value.kind === "waiting" ? "" : (connection.value.device ?? "A device"),
);

const connectedTitle = computed(() => `${deviceLabel.value} is connected`);

const connectedDetail = computed(() => {
  const current = connection.value;
  if (current.kind !== "connected" || current.mangaCount === null) {
    return `It reached the server with the key "${props.apiKey.name}".`;
  }
  return `The library on "${props.apiKey.name}" has ${countOf(current.mangaCount, "manga", "manga")}.`;
});

const failedTitle = computed(() => `${deviceLabel.value} reached the server, but its sync failed`);

const announcement = computed(() => {
  switch (connection.value.kind) {
    case "connected":
      return connectedTitle.value;
    case "failed":
      return failedTitle.value;
    default:
      return timedOut.value ? TIMED_OUT_TEXT : "";
  }
});

const giveUpLater = () => {
  clearTimeout(giveUpTimer);
  giveUpTimer = setTimeout(() => {
    polling.value = false;
    timedOut.value = true;
  }, GIVE_UP_MS);
};

const keepWaiting = () => {
  timedOut.value = false;
  polling.value = true;
  giveUpLater();
};

giveUpLater();

onBeforeUnmount(() => clearTimeout(giveUpTimer));
</script>
