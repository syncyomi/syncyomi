<template>
  <AttentionBanner :items="attention" />

  <ul class="grid grid-cols-2 gap-3 lg:grid-cols-4" role="list">
    <li v-for="tile in tiles" :key="tile.label" class="flex min-w-0 flex-col">
      <OverviewTile class="flex-1" :tile="tile" />
    </li>
  </ul>

  <div class="grid items-start gap-4 lg:grid-cols-2">
    <section :aria-labelledby="keysTitleId" :class="CARD_CLASS">
      <div :class="CARD_HEADER_CLASS">
        <h2 :id="keysTitleId" class="grow text-[15px] font-semibold">API keys</h2>
        <RouterLink :class="TEXT_LINK" :to="{ name: 'Keys' }">Manage<span class="sr-only"> API keys</span></RouterLink>
      </div>
      <ul role="list">
        <li v-for="row in keyRows" :key="row.apiKey.key" class="border-t border-border">
          <RouterLink
            class="flex min-h-14 items-center gap-3 px-4 py-3 transition-colors duration-150 hover:bg-accent focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
            :to="{ name: 'Keys', query: { key: row.apiKey.name } }"
          >
            <span class="flex min-w-0 flex-1 flex-col">
              <span class="font-medium break-words">{{ row.apiKey.name }}</span>
              <span v-if="row.loading" class="mt-1 flex">
                <span aria-hidden="true" class="inline-block h-4 w-32 animate-pulse rounded-md bg-primary/10" />
                <span class="sr-only">, loading</span>
              </span>
              <span v-else-if="row.detail" class="text-[13px] text-muted-foreground"
                ><span class="sr-only">, </span>{{ row.detail }}</span
              >
            </span>
            <span v-if="!row.loading" class="shrink-0"><span class="sr-only">, </span><KeyHealthBadge :health="row.health" /></span>
          </RouterLink>
        </li>
      </ul>
    </section>

    <section :aria-labelledby="activityTitleId" :class="CARD_CLASS">
      <div :class="CARD_HEADER_CLASS">
        <h2 :id="activityTitleId" class="grow text-[15px] font-semibold">Recent activity</h2>
        <RouterLink :class="TEXT_LINK" :to="{ name: 'Logs' }">Open logs</RouterLink>
      </div>
      <div v-if="devicesPending" aria-busy="true" class="flex flex-col gap-3 border-t border-border px-4 py-3">
        <span class="sr-only">Loading recent activity</span>
        <Skeleton class="h-10 w-full" />
        <Skeleton class="h-10 w-full" />
      </div>
      <template v-else>
        <ul v-if="activity.length" role="list">
          <li v-for="line in activity" :key="line.id" class="flex flex-col border-t border-border px-4 py-2.5">
            <span :class="line.failed && 'font-medium text-callout-attention-foreground'" class="break-words">{{
              line.text
            }}</span>
            <span class="text-[13px] break-words text-muted-foreground">
              <RelativeTime :value="line.at" /><template v-if="line.detail"> · {{ line.detail }}</template>
            </span>
          </li>
        </ul>
        <p v-if="note" class="border-t border-border px-4 py-3 text-muted-foreground">{{ note }}</p>
      </template>
    </section>
  </div>

  <ServerRow />
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { RouterLink } from "vue-router";
import { Skeleton } from "@/components/ui/skeleton";
import RelativeTime from "@/components/common/RelativeTime.vue";
import { TEXT_LINK } from "@/components/common/linkStyles";
import KeyHealthBadge from "@/components/keys/KeyHealthBadge.vue";
import { keyHealth } from "@/components/keys/syncKeyModel";
import AttentionBanner from "./AttentionBanner.vue";
import OverviewTile from "./OverviewTile.vue";
import ServerRow from "./ServerRow.vue";
import {
  activityNote,
  attentionItems,
  keyRowDetail,
  recentActivity,
  summaryTiles,
  type KeySnapshot,
} from "./overviewModel";

const CARD_CLASS = "flex min-w-0 flex-col rounded-lg border border-border bg-card text-card-foreground";
const CARD_HEADER_CLASS = "flex items-center gap-3 px-4 pt-2 pb-1";

const props = defineProps<{ snapshots: readonly KeySnapshot[] }>();

const keysTitleId = useId();
const activityTitleId = useId();

const now = computed(() => Math.max(Date.now(), ...props.snapshots.map((snapshot) => snapshot.fetchedAt)));
const devicesPending = computed(() => props.snapshots.some((snapshot) => snapshot.devicesPending));
const attention = computed(() => attentionItems(props.snapshots, now.value));
const tiles = computed(() => summaryTiles(props.snapshots, now.value));
const activity = computed(() => recentActivity(props.snapshots, now.value));
const note = computed(() => activityNote(props.snapshots, activity.value.length));

const keyRows = computed(() =>
  props.snapshots.map((snapshot) => {
    const health = keyHealth(snapshot.status, snapshot.fetchedAt);
    return {
      apiKey: snapshot.apiKey,
      loading: snapshot.statusPending,
      health,
      detail: keyRowDetail(snapshot, health),
    };
  }),
);
</script>
