<template>
  <div>
    <Alert v-if="connection.kind === 'connected'" role="none" variant="good">
      <CheckIcon aria-hidden="true" />
      <AlertTitle class="line-clamp-none break-words">{{ connectedTitle }}</AlertTitle>
      <AlertDescription>{{ connectedDetail }}</AlertDescription>
    </Alert>

    <Alert v-else-if="connection.kind === 'failed'" role="none" variant="attention">
      <CircleAlertIcon aria-hidden="true" />
      <AlertTitle class="line-clamp-none break-words">{{ failedTitle }}</AlertTitle>
      <AlertDescription class="break-words">{{ connection.explanation.title }}</AlertDescription>
    </Alert>

    <Alert v-else-if="timedOut" role="none">
      <AlertTitle class="line-clamp-none">{{ TIMED_OUT_TEXT }}</AlertTitle>
      <AlertDescription class="mt-2">
        <Button class="min-h-11 px-3.5" type="button" variant="outline" @click="keepWaiting">
          Keep waiting
        </Button>
      </AlertDescription>
    </Alert>

    <Alert
      v-else
      ref="waitingBox"
      class="outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      role="none"
      tabindex="-1"
    >
      <Spinner aria-hidden="true" class="motion-reduce:animate-none" role="presentation" />
      <AlertTitle>Waiting for the device…</AlertTitle>
      <AlertDescription>Nothing yet. You can leave this open.</AlertDescription>
    </Alert>

    <p class="sr-only" role="status">{{ announcement }}</p>
  </div>
</template>

<script lang="ts" setup>
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, useTemplateRef, watch } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { CheckIcon, CircleAlertIcon } from "@lucide/vue";
import { focusElement } from "@/lib/focus";
import { countOf } from "@/utils/count";
import { devicesQuery, statusQuery } from "@/api/syncQueries";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/ui/spinner";
import { detectConnection, type Connection } from "./connectModel";

const POLL_MS = 3_000;
const GIVE_UP_MS = 10 * 60_000;
const TIMED_OUT_TEXT = "Still waiting. Check the address and key in the app, then tap Sync now.";

const props = defineProps<{ apiKey: APIKey }>();

const openedAt = Date.now();

const waitingBox = useTemplateRef<InstanceType<typeof Alert>>("waitingBox");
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
  focusElement(waitingBox.value?.$el);
};

giveUpLater();

onBeforeUnmount(() => clearTimeout(giveUpTimer));
</script>
