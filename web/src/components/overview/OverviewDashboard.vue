<template>
  <AttentionBanner :items="attention" />

  <dl class="grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-3">
    <div :class="TILE_CLASS">
      <dt :class="LABEL_CLASS">Last sync</dt>
      <template v-if="lastSync">
        <dd :class="VALUE_CLASS"><RelativeTime :value="lastSync.at" /></dd>
        <dd :class="LABEL_CLASS" class="break-words">
          {{ lastSync.device ? `${lastSync.device} on "${lastSync.keyName}"` : `On "${lastSync.keyName}"` }}
        </dd>
      </template>
      <dd v-else-if="statusesPending"><Skeleton :class="SKELETON_CLASS" /></dd>
      <template v-else>
        <dd :class="VALUE_CLASS">Not yet</dd>
        <dd :class="LABEL_CLASS">No device has uploaded a library.</dd>
      </template>
    </div>

    <div :class="TILE_CLASS">
      <dt :class="LABEL_CLASS">Devices</dt>
      <dd v-if="devicesPending"><Skeleton :class="SKELETON_CLASS" /></dd>
      <template v-else-if="devices">
        <dd :class="VALUE_CLASS">{{ formatCount(devices.count) }}</dd>
        <dd v-if="devices.summary" :class="LABEL_CLASS">{{ devices.summary }}</dd>
      </template>
      <template v-else>
        <dd :class="VALUE_CLASS">Unknown</dd>
        <dd :class="LABEL_CLASS">Could not load every key's devices.</dd>
      </template>
    </div>

    <div :class="TILE_CLASS">
      <dt :class="LABEL_CLASS">Libraries</dt>
      <template v-if="library">
        <dd :class="VALUE_CLASS">{{ countOf(library.manga, "manga", "manga") }}</dd>
        <dd :class="LABEL_CLASS">across {{ countOf(library.keysInUse, "key", "keys") }} in use</dd>
      </template>
      <dd v-else-if="statusesPending"><Skeleton :class="SKELETON_CLASS" /></dd>
      <template v-else>
        <dd :class="VALUE_CLASS">Not counted yet</dd>
        <dd :class="LABEL_CLASS">Counts show after a sync from an up-to-date app.</dd>
      </template>
    </div>

    <div :class="TILE_CLASS">
      <dt :class="LABEL_CLASS">Server backups</dt>
      <template v-if="backups">
        <dd :class="VALUE_CLASS">{{ formatBytes(backups.bytes) }}</dd>
        <dd :class="LABEL_CLASS">
          {{ [`across ${countOf(backups.keys, "key", "keys")}`, backups.next].filter(Boolean).join(" · ") }}
        </dd>
      </template>
      <dd v-else-if="statusesPending"><Skeleton :class="SKELETON_CLASS" /></dd>
      <template v-else>
        <dd :class="VALUE_CLASS">None yet</dd>
        <dd :class="LABEL_CLASS">{{ firstBackup }}</dd>
      </template>
    </div>
  </dl>

  <div class="grid items-start gap-4 lg:grid-cols-2">
    <section :aria-labelledby="keysTitleId" :class="CARD_CLASS">
      <div :class="CARD_HEADER_CLASS">
        <h2 :id="keysTitleId" class="grow text-[15px] font-semibold">API keys</h2>
        <RouterLink :class="LINK_CLASS" :to="{ name: 'Keys' }">Manage<span class="sr-only"> API keys</span></RouterLink>
      </div>
      <ul>
        <li v-for="row in keyRows" :key="row.apiKey.key" class="border-t border-border">
          <RouterLink
            class="flex min-h-14 items-center gap-3 px-4 py-3 transition-colors duration-150 hover:bg-accent focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
            :to="{ name: 'Keys', query: { key: row.apiKey.name } }"
          >
            <span class="flex min-w-0 flex-1 flex-col">
              <span class="font-medium break-words">{{ row.apiKey.name }}</span>
              <Skeleton v-if="row.loading" class="mt-1 h-4 w-32" />
              <span v-else-if="row.detail" class="text-[13px] text-muted-foreground"
                ><span class="sr-only">, </span>{{ row.detail }}</span
              >
            </span>
            <Skeleton v-if="row.loading" class="h-5 w-20 rounded-full" />
            <span v-else class="shrink-0"><span class="sr-only">, </span><KeyHealthBadge :health="row.health" /></span>
          </RouterLink>
        </li>
      </ul>
    </section>

    <section :aria-labelledby="activityTitleId" :class="CARD_CLASS">
      <div :class="CARD_HEADER_CLASS">
        <h2 :id="activityTitleId" class="grow text-[15px] font-semibold">Recent activity</h2>
        <RouterLink :class="LINK_CLASS" :to="{ name: 'Logs' }">Open logs</RouterLink>
      </div>
      <div v-if="devicesPending" aria-busy="true" class="flex flex-col gap-3 border-t border-border px-4 py-3">
        <span class="sr-only">Loading recent activity</span>
        <Skeleton class="h-10 w-full" />
        <Skeleton class="h-10 w-full" />
      </div>
      <p v-else-if="!activity.length" class="border-t border-border px-4 py-3 text-muted-foreground">
        No device has synced yet.
      </p>
      <ul v-else>
        <li v-for="line in activity" :key="line.id" class="flex flex-col border-t border-border px-4 py-2.5">
          <span
            :class="line.failed && 'font-medium text-amber-800 dark:text-amber-300'"
            class="break-words"
          >{{ line.text }}</span>
          <span class="text-[13px] break-words text-muted-foreground">
            <RelativeTime :value="line.at" /><template v-if="line.detail"> · {{ line.detail }}</template>
          </span>
        </li>
      </ul>
    </section>
  </div>

  <ServerRow />
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { RouterLink } from "vue-router";
import { Skeleton } from "@/components/ui/skeleton";
import RelativeTime from "@/components/common/RelativeTime.vue";
import KeyHealthBadge from "@/components/keys/KeyHealthBadge.vue";
import { countOf, formatCount } from "@/utils/count";
import { formatBytes, keyHealth } from "@/components/keys/syncKeyModel";
import AttentionBanner from "./AttentionBanner.vue";
import ServerRow from "./ServerRow.vue";
import {
  attentionItems,
  backupTotals,
  deviceTotals,
  firstBackupNote,
  keyRowDetail,
  latestSync,
  libraryTotals,
  recentActivity,
  type KeySnapshot,
} from "./overviewModel";

const TILE_CLASS = "flex min-w-0 flex-col gap-0.5 rounded-lg border border-border bg-card p-4 text-card-foreground";
const LABEL_CLASS = "text-[13px] text-muted-foreground";
const VALUE_CLASS = "text-[22px] leading-tight font-semibold";
const SKELETON_CLASS = "mt-1 h-7 w-28";
const CARD_CLASS = "flex min-w-0 flex-col rounded-lg border border-border bg-card text-card-foreground";
const CARD_HEADER_CLASS = "flex items-center gap-3 px-4 pt-2 pb-1";
const LINK_CLASS =
  "inline-flex min-h-11 items-center rounded-sm font-medium text-link underline-offset-2 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring";

const props = defineProps<{ snapshots: readonly KeySnapshot[]; devicesPending: boolean }>();

const keysTitleId = useId();
const activityTitleId = useId();

const now = computed(() => Math.max(Date.now(), ...props.snapshots.map((snapshot) => snapshot.fetchedAt)));
const statusesPending = computed(() => props.snapshots.some((snapshot) => snapshot.statusPending));
const attention = computed(() => attentionItems(props.snapshots, now.value));
const lastSync = computed(() => latestSync(props.snapshots));
const devices = computed(() => deviceTotals(props.snapshots));
const library = computed(() => libraryTotals(props.snapshots));
const backups = computed(() => backupTotals(props.snapshots, now.value));
const firstBackup = computed(() => firstBackupNote(props.snapshots, now.value));
const activity = computed(() => recentActivity(props.snapshots, now.value));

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
