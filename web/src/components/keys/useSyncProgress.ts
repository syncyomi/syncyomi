import { computed, shallowRef, watch, type ComputedRef, type Ref, type ShallowRef } from "vue";
import { useQuery, useQueryClient } from "@tanstack/vue-query";
import { progressQuery, reloadNewestSyncLogPage, syncKeys } from "@/api/syncQueries";
import { syncActivityStamp } from "./syncHistoryModel";
import { shouldPollProgress, syncWork, trackWork, type EstimateState } from "./syncProgressModel";

const POLL_MS = 1_000;
const RETRY_MS = 5_000;

export interface KeySyncProgress {
  readonly syncs: ComputedRef<readonly SyncProgress[]>;
  readonly estimates: ShallowRef<ReadonlyMap<string, EstimateState>>;
  readonly fetchedAt: ComputedRef<number>;
}

export const useSyncProgress = (
  key: string,
  status: Readonly<Ref<SyncStatus | null | undefined>>,
  statusAt: Readonly<Ref<number>>,
): KeySyncProgress => {
  const queryClient = useQueryClient();
  const listed = shallowRef<readonly SyncProgress[]>([]);
  const estimates = shallowRef<ReadonlyMap<string, EstimateState>>(new Map());

  const active = computed(() => shouldPollProgress(status.value, listed.value.length, statusAt.value));
  const query = useQuery({
    ...progressQuery(key),
    enabled: active,
    refetchInterval: (current) => (current.state.status === "error" ? RETRY_MS : POLL_MS),
  });
  const fetchedAt = computed(() => query.dataUpdatedAt.value || Date.now());

  const refreshAfterSync = async () => {
    const before = syncActivityStamp(status.value);
    void queryClient.invalidateQueries({ queryKey: syncKeys.devices(key) });
    await queryClient.invalidateQueries({ queryKey: syncKeys.status(key) });
    if (syncActivityStamp(status.value) === before) void reloadNewestSyncLogPage(queryClient, key);
  };

  watch(
    [() => query.data.value, () => query.isError.value, () => query.dataUpdatedAt.value] as const,
    ([data, failed, at]) => {
      const previous = listed.value;
      const current = failed ? [] : (data?.syncs ?? []);
      listed.value = current;

      const next = new Map<string, EstimateState>();
      for (const sync of current) {
        const work = syncWork(sync);
        if (work) next.set(sync.device_id, trackWork(estimates.value.get(sync.device_id), work, at));
      }
      estimates.value = next;

      const open = new Set(current.map((sync) => sync.device_id));
      if (previous.some((sync) => !open.has(sync.device_id))) void refreshAfterSync();
    },
    { immediate: true },
  );

  return { syncs: computed(() => listed.value), estimates, fetchedAt };
};
