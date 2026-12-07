import { computed, watch, type ComputedRef } from "vue";
import { useQueries, useQuery, useQueryClient } from "@tanstack/vue-query";
import { useDocumentVisibility, useIntervalFn, useTimestamp } from "@vueuse/core";
import { apiKeysQuery, statusQuery } from "@/api/syncQueries";
import { openSyncCount, syncingTotal } from "@/components/keys/syncProgressModel";

const RECHECK_MS = 15_000;

export const useSyncingCount = (): ComputedRef<number> => {
  const queryClient = useQueryClient();
  const visibility = useDocumentVisibility();
  const now = useTimestamp({ scheduler: (update) => useIntervalFn(update, RECHECK_MS) });
  const keys = useQuery({ ...apiKeysQuery, enabled: false });
  const statuses = useQueries({
    queries: computed(() =>
      (keys.data.value ?? []).map((apiKey) => ({ ...statusQuery(apiKey.key), enabled: false })),
    ),
  });

  const count = computed(() =>
    syncingTotal(
      statuses.value.map((status) => status.data),
      now.value,
    ),
  );

  const recheck = () => {
    if (visibility.value === "hidden") return;
    (keys.data.value ?? []).forEach((apiKey, index) => {
      if (openSyncCount(statuses.value[index]?.data, now.value) === 0) return;
      void queryClient.fetchQuery({ ...statusQuery(apiKey.key), staleTime: RECHECK_MS }).catch(() => undefined);
    });
  };

  const { pause, resume } = useIntervalFn(recheck, RECHECK_MS, { immediate: false });
  watch(() => count.value > 0, (syncing) => (syncing ? resume() : pause()), { immediate: true });

  return count;
};
