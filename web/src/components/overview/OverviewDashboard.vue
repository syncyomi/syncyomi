<template>
  <AttentionBanner :items="attention" />

  <ul class="grid grid-cols-2 gap-3 lg:grid-cols-4" role="list">
    <li v-for="tile in tiles" :key="tile.label" class="flex min-w-0 flex-col">
      <OverviewTile class="flex-1" :tile="tile" />
    </li>
  </ul>

  <div class="grid items-start gap-4 lg:grid-cols-2">
    <section :aria-labelledby="keysTitleId" class="min-w-0">
      <Card class="gap-0 py-0">
        <CardHeader :class="CARD_HEADER_CLASS">
          <h2 :id="keysTitleId" class="grow text-[0.9375rem] font-semibold">API keys</h2>
          <CardAction class="self-center">
            <Button as-child :class="LINK_BUTTON_CLASS" variant="link">
              <RouterLink :to="{ name: 'Keys' }">Manage<span class="sr-only"> API keys</span></RouterLink>
            </Button>
          </CardAction>
        </CardHeader>
        <ul role="list">
          <li v-for="row in keyRows" :key="row.apiKey.key" class="border-t">
            <Item as-child class="min-h-14 flex-nowrap gap-3 rounded-none" size="sm">
              <RouterLink :to="{ name: 'Keys', query: { key: row.apiKey.name } }">
                <ItemContent class="min-w-0 gap-0">
                  <span class="font-medium break-words">{{ row.apiKey.name }}</span>
                  <template v-if="row.loading">
                    <Skeleton class="mt-1 h-4 w-32" />
                    <span class="sr-only">, loading</span>
                  </template>
                  <span v-else-if="row.detail" class="text-[0.8125rem] text-muted-foreground"
                    ><span class="sr-only">, </span>{{ row.detail }}</span
                  >
                </ItemContent>
                <ItemActions v-if="!row.loading"
                  ><span class="sr-only">, </span><KeyHealthBadge :health="row.health"
                /></ItemActions>
              </RouterLink>
            </Item>
          </li>
        </ul>
      </Card>
    </section>

    <section :aria-labelledby="activityTitleId" class="min-w-0">
      <Card class="gap-0 py-0">
        <CardHeader :class="CARD_HEADER_CLASS">
          <h2 :id="activityTitleId" class="grow text-[0.9375rem] font-semibold">Recent activity</h2>
          <CardAction class="self-center">
            <Button as-child :class="LINK_BUTTON_CLASS" variant="link">
              <RouterLink :to="{ name: 'Logs' }">View logs</RouterLink>
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent v-if="devicesPending" aria-busy="true" class="flex flex-col gap-3 border-t px-4 py-3">
          <span class="sr-only">Loading recent activity</span>
          <Skeleton class="h-10 w-full" />
          <Skeleton class="h-10 w-full" />
        </CardContent>
        <template v-else>
          <ul v-if="activity.length" role="list">
            <Item
              v-for="line in activity"
              :key="line.id"
              as="li"
              class="flex-col items-stretch gap-0 rounded-none border-x-0 border-b-0 py-2.5"
              size="sm"
              variant="outline"
            >
              <ItemTitle
                :class="line.failed ? 'text-callout-attention-foreground' : 'font-normal'"
                class="block w-full text-sm leading-normal break-words"
                >{{ line.text }}</ItemTitle
              >
              <ItemDescription class="line-clamp-none text-[0.8125rem] text-pretty break-words">
                <RelativeTime :value="line.at" /><template v-if="line.detail"> · {{ line.detail }}</template>
              </ItemDescription>
            </Item>
          </ul>
          <p v-if="note" class="border-t px-4 py-3 text-muted-foreground">{{ note }}</p>
        </template>
      </Card>
    </section>
  </div>

  <div class="grid gap-4 @5xl:grid-cols-2">
    <ServerRow />
  </div>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { RouterLink } from "vue-router";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardHeader } from "@/components/ui/card";
import { Item, ItemActions, ItemContent, ItemDescription, ItemTitle } from "@/components/ui/item";
import { Skeleton } from "@/components/ui/skeleton";
import RelativeTime from "@/components/common/RelativeTime.vue";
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

const CARD_HEADER_CLASS = "flex items-center gap-3 px-4 pt-2 pb-1";
const LINK_BUTTON_CLASS = "min-h-11 px-0";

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
