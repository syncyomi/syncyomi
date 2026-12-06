import { computed, ref, shallowRef, watch, type ComputedRef, type Ref, type ShallowRef } from "vue";
import { useQuery, useQueryClient } from "@tanstack/vue-query";
import { progressQuery, reloadSyncLog, syncKeys } from "@/api/syncQueries";
import { hasNewSyncHistory } from "./syncHistoryModel";
import {
  progressPollInterval,
  syncAnnouncement,
  syncWork,
  trackWork,
  type EstimateState,
} from "./syncProgressModel";

const MAX_FAILED_POLLS = 3;

export interface KeySyncProgress {
  readonly syncs: ComputedRef<readonly SyncProgress[]>;
  readonly estimates: ShallowRef<ReadonlyMap<string, EstimateState>>;
  readonly fetchedAt: ComputedRef<number>;
  readonly announcement: Ref<string>;
}

export const useSyncProgress = (
  key: string,
  status: Readonly<Ref<SyncStatus | null | undefined>>,
): KeySyncProgress => {
  const queryClient = useQueryClient();
  const listed = shallowRef<readonly SyncProgress[]>([]);
  const estimates = shallowRef<ReadonlyMap<string, EstimateState>>(new Map());
  const announcement = ref("");
  let failedPolls = 0;

  const query = useQuery({
    ...progressQuery(key),
    refetchInterval: (current) =>
      progressPollInterval(current.state.data?.syncs.length ?? 0, current.state.status === "error"),
  });

  const refreshAfterSync = async () => {
    const before = status.value;
    void queryClient.invalidateQueries({ queryKey: syncKeys.devices(key) });
    await queryClient.invalidateQueries({ queryKey: syncKeys.status(key) });
    if (!hasNewSyncHistory(before, status.value)) void reloadSyncLog(queryClient, key);
  };

  watch(
    [
      () => query.data.value,
      () => query.isError.value,
      () => query.dataUpdatedAt.value,
      () => query.errorUpdateCount.value,
    ] as const,
    ([data, failed, at]) => {
      if (failed) {
        failedPolls += 1;
        if (failedPolls >= MAX_FAILED_POLLS && listed.value.length > 0) {
          listed.value = [];
          estimates.value = new Map();
          void queryClient.invalidateQueries({ queryKey: syncKeys.status(key) });
        }
        return;
      }
      failedPolls = 0;
      const previous = listed.value;
      const current = data?.syncs ?? [];
      listed.value = current;

      const next = new Map<string, EstimateState>();
      for (const sync of current) {
        const work = syncWork(sync);
        if (work) next.set(sync.device_id, trackWork(estimates.value.get(sync.device_id), work, at));
      }
      estimates.value = next;

      announcement.value = syncAnnouncement(previous, current) ?? announcement.value;
      const wasOpen = new Set(previous.map((sync) => sync.device_id));
      const open = new Set(current.map((sync) => sync.device_id));
      if (previous.some((sync) => !open.has(sync.device_id))) void refreshAfterSync();
      else if (current.some((sync) => !wasOpen.has(sync.device_id))) {
        void queryClient.invalidateQueries({ queryKey: syncKeys.status(key) });
      }
    },
    { immediate: true },
  );

  return {
    syncs: computed(() => listed.value),
    estimates,
    fetchedAt: computed(() => query.dataUpdatedAt.value),
    announcement,
  };
};
