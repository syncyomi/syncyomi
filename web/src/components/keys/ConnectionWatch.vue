<template>
  <div>
    <div
      v-if="connection.kind === 'connected'"
      :class="cn(CALLOUT_TONES.good.box, 'flex items-center gap-3 rounded-lg px-3.5 py-3')"
    >
      <CheckIcon aria-hidden="true" class="size-4.5 shrink-0" />
      <div class="flex min-w-0 flex-1 flex-col">
        <span :class="cn(CALLOUT_TONES.good.heading, 'font-medium break-words')">{{ connectedTitle }}</span>
        <span class="text-[13px]">{{ connectedDetail }}</span>
      </div>
    </div>

    <div
      v-else-if="connection.kind === 'failed'"
      :class="cn(CALLOUT_TONES.attention.box, 'flex flex-col gap-0.5 rounded-lg px-3.5 py-3')"
    >
      <span :class="cn(CALLOUT_TONES.attention.heading, 'font-medium break-words')">{{ failedTitle }}</span>
      <span class="text-[13px] break-words">{{ connection.explanation.title }}</span>
    </div>

    <div
      v-else-if="timedOut"
      class="flex flex-wrap items-center gap-3 rounded-lg border border-dashed border-input px-3.5 py-3"
    >
      <span class="min-w-0 flex-[1_1_240px]">{{ TIMED_OUT_TEXT }}</span>
      <Button class="min-h-11 px-3.5" type="button" variant="outline" @click="keepWaiting">
        Keep waiting
      </Button>
    </div>

    <div
      v-else
      ref="waitingBox"
      class="flex items-center gap-3 rounded-lg border border-dashed border-input px-3.5 py-3 outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      tabindex="-1"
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
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, useTemplateRef, watch } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { CheckIcon } from "@lucide/vue";
import { cn } from "@/lib/utils";
import { focusElement } from "@/lib/focus";
import { countOf } from "@/utils/count";
import { devicesQuery, statusQuery } from "@/api/syncQueries";
import { CALLOUT_TONES } from "@/components/common/calloutTones";
import { Button } from "@/components/ui/button";
import { detectConnection, type Connection } from "./connectModel";

const POLL_MS = 3_000;
const GIVE_UP_MS = 10 * 60_000;
const TIMED_OUT_TEXT = "Still waiting. Check the address and key in the app, then tap Sync now.";

const props = defineProps<{ apiKey: APIKey }>();

const openedAt = Date.now();

const waitingBox = useTemplateRef<HTMLElement>("waitingBox");
const polling = ref(true);
const timedOut = ref(false);
let giveUpTimer: ReturnType<typeof setTimeout> | undefined;

const pollInterval = computed(() => (polling.value ? POLL_MS : false));
const devices = useQuery({ ...devicesQuery(props.apiKey.key), refetchInterval: pollInterval });
const status = useQuery({ ...statusQuery(props.apiKey.key), refetchInterval: pollInterval });

const idsOf = (list: readonly SyncDevice[] | undefined): ReadonlySet<number> | null =>
  list ? new Set(list.map((device) => device.id)) : null;

const knownDeviceIds = shallowRef<ReadonlySet<number> | null>(idsOf(devices.data.value));
const hadStatus = ref<boolean | null>(status.data.value === undefined ? null : Boolean(status.data.value));

watch(
  () => devices.isFetchedAfterMount.value && devices.isSuccess.value,
  (fresh) => {
    if (fresh && !knownDeviceIds.value) knownDeviceIds.value = idsOf(devices.data.value);
  },
  { immediate: true },
);

watch(
  () => status.isFetchedAfterMount.value && status.isSuccess.value,
  (fresh) => {
    if (fresh && hadStatus.value === null) hadStatus.value = Boolean(status.data.value);
  },
  { immediate: true },
);

const connection = computed<Connection>(() =>
  detectConnection(
    { deviceIds: knownDeviceIds.value, hadStatus: hadStatus.value, openedAt },
    devices.data.value ?? [],
    status.data.value,
  ),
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

const keepWaiting = async () => {
  timedOut.value = false;
  polling.value = true;
  giveUpLater();
  await nextTick();
  focusElement(waitingBox.value);
};

giveUpLater();

onBeforeUnmount(() => clearTimeout(giveUpTimer));
</script>
