<template>
  <PageHeader ref="header" :description="heading.description" :title="heading.title" />

  <div
    v-if="keysQuery.isError.value"
    class="flex flex-wrap items-center gap-4 rounded-lg border border-border bg-card p-5"
    role="alert"
  >
    <p class="grow">Could not load your API keys.</p>
    <Button class="min-h-11 px-4" variant="outline" @click="keysQuery.refetch()">Try again</Button>
  </div>

  <div v-else-if="isLoading" aria-busy="true" class="flex flex-col gap-5">
    <span class="sr-only" role="status">Loading the overview</span>
    <div class="grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-3">
      <Skeleton v-for="tile in 4" :key="tile" class="h-24 rounded-lg" />
    </div>
    <Skeleton class="h-48 rounded-lg" />
  </div>

  <FirstRun
    v-else-if="stage.kind === 'create-key' || stage.kind === 'connect-device'"
    :connect-key="stage.kind === 'connect-device' ? stage.apiKey : null"
    @connect="openConnect"
  />

  <OverviewDashboard v-else :devices-pending="devicesPending" :snapshots="snapshots" />

  <ConnectDeviceDialog
    v-if="connectKey"
    v-model:open="connectOpen"
    :api-key="connectKey"
    @close-auto-focus="returnFocus"
  />
</template>

<script lang="ts" setup>
import { computed, ref, shallowRef, useTemplateRef, watch } from "vue";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import PageHeader from "@/components/shell/PageHeader.vue";
import ConnectDeviceDialog from "@/components/keys/ConnectDeviceDialog.vue";
import FirstRun from "@/components/overview/FirstRun.vue";
import OverviewDashboard from "@/components/overview/OverviewDashboard.vue";
import { overviewStage, type OverviewStage } from "@/components/overview/overviewModel";
import { useOverviewData } from "@/components/overview/useOverviewData";

const LOADING: OverviewStage = { kind: "loading" };
const OVERVIEW_HEADING = {
  title: "Overview",
  description: "How your libraries and devices are doing right now.",
};
const WELCOME_HEADING = {
  title: "Welcome to SyncYomi",
  description: "Two steps and your library is the same on every device.",
};

const header = useTemplateRef<InstanceType<typeof PageHeader>>("header");
const { keysQuery, snapshots, devicesPending } = useOverviewData();

const latestStage = computed<OverviewStage>(() =>
  keysQuery.isPending.value ? LOADING : overviewStage(snapshots.value),
);
const stage = shallowRef<OverviewStage>(LOADING);
watch(
  latestStage,
  (next) => {
    if (next.kind !== "loading" || stage.value.kind === "loading") stage.value = next;
  },
  { immediate: true },
);

const isLoading = computed(() => stage.value.kind === "loading");
const isFirstRun = computed(
  () => stage.value.kind === "create-key" || stage.value.kind === "connect-device",
);
const heading = computed(() => (isFirstRun.value ? WELCOME_HEADING : OVERVIEW_HEADING));

const connectKey = ref<APIKey | null>(null);
const connectOpen = ref(false);
let connectTrigger: Element | null = null;

const openConnect = (apiKey: APIKey, trigger: Element | null) => {
  connectKey.value = apiKey;
  connectTrigger = trigger;
  connectOpen.value = true;
};

const returnFocus = (event: Event) => {
  if (connectTrigger?.isConnected) return;
  event.preventDefault();
  header.value?.focusTitle();
};
</script>
