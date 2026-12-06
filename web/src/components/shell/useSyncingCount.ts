import { computed, type ComputedRef } from "vue";
import { useQueries, useQuery } from "@tanstack/vue-query";
import { useTimestamp } from "@vueuse/core";
import { apiKeysQuery, statusQuery } from "@/api/syncQueries";
import { syncingTotal } from "@/components/keys/syncProgressModel";

const RECHECK_MS = 30_000;

export const useSyncingCount = (): ComputedRef<number> => {
  const keys = useQuery({ ...apiKeysQuery, enabled: false });
  const statuses = useQueries({
    queries: computed(() =>
      (keys.data.value ?? []).map((apiKey) => ({ ...statusQuery(apiKey.key), enabled: false })),
    ),
  });
  const now = useTimestamp({ interval: RECHECK_MS });

  return computed(() =>
    syncingTotal(
      statuses.value.map((status) => ({ status: status.data, updatedAt: status.dataUpdatedAt })),
      now.value,
    ),
  );
};
