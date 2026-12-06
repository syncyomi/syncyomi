<template>
  <PageHeader ref="header" :description="heading.description" :title="heading.title" />

  <LoadError
    v-if="keysQuery.isError.value"
    message="Could not load your API keys."
    @retry="keysQuery.refetch()"
  />

  <div v-else-if="isLoading" aria-busy="true" class="flex flex-col gap-5">
    <span class="sr-only" role="status">Loading the overview</span>
    <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <Skeleton v-for="tile in 4" :key="tile" class="h-28 rounded-xl" />
    </div>
    <Skeleton class="h-48 rounded-lg" />
  </div>

  <FirstRun v-else-if="firstRunStage" :stage="firstRunStage" @connect="openConnect" />

  <OverviewDashboard v-else :snapshots="snapshots" />

  <ConnectDeviceDialog
    v-if="connectKey"
    v-model:open="connectOpen"
    :api-key="connectKey"
    @close-auto-focus="returnFocus"
  />
</template>

<script lang="ts" setup>
import { computed, ref, shallowRef, useTemplateRef, watch } from "vue";
import { Skeleton } from "@/components/ui/skeleton";
import LoadError from "@/components/common/LoadError.vue";
import PageHeader from "@/components/shell/PageHeader.vue";
import ConnectDeviceDialog from "@/components/keys/ConnectDeviceDialog.vue";
import FirstRun from "@/components/overview/FirstRun.vue";
import OverviewDashboard from "@/components/overview/OverviewDashboard.vue";
import {
  overviewStage,
  setupProgress,
  type FirstRunStage,
  type OverviewStage,
} from "@/components/overview/overviewModel";
import { useOverviewData } from "@/components/overview/useOverviewData";

const LOADING: OverviewStage = { kind: "loading" };
const OVERVIEW_HEADING = {
  title: "Overview",
  description: "How your libraries and devices are doing right now.",
};

const header = useTemplateRef<InstanceType<typeof PageHeader>>("header");
const { keysQuery, snapshots } = useOverviewData();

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
const firstRunStage = computed<FirstRunStage | null>(() =>
  stage.value.kind === "create-key" || stage.value.kind === "connect-device" ? stage.value : null,
);
const heading = computed(() =>
  firstRunStage.value
    ? { title: "Welcome to SyncYomi", description: setupProgress(firstRunStage.value).description }
    : OVERVIEW_HEADING,
);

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
