import { computed, type ComputedRef } from "vue";
import { useQueries, useQuery, type UseQueryReturnType } from "@tanstack/vue-query";
import { apiKeysQuery, devicesQuery, statusQuery } from "@/api/syncQueries";
import type { KeySnapshot } from "./overviewModel";

const DEVICES_REFRESH_MS = 60_000;

export interface OverviewData {
  readonly keysQuery: UseQueryReturnType<APIKey[], Error>;
  readonly snapshots: ComputedRef<KeySnapshot[]>;
  readonly devicesPending: ComputedRef<boolean>;
}

export const useOverviewData = (): OverviewData => {
  const keysQuery = useQuery(apiKeysQuery);
  const keys = computed(() => keysQuery.data.value ?? []);

  const statuses = useQueries({
    queries: computed(() => keys.value.map((apiKey) => statusQuery(apiKey.key))),
  });
  const devices = useQueries({
    queries: computed(() =>
      keys.value.map((apiKey) => ({
        ...devicesQuery(apiKey.key),
        staleTime: DEVICES_REFRESH_MS,
        refetchInterval: DEVICES_REFRESH_MS,
      })),
    ),
  });

  const snapshots = computed(() =>
    keys.value.map((apiKey, index): KeySnapshot => {
      const status = statuses.value[index];
      const deviceList = devices.value[index];
      return {
        apiKey,
        status: !status || status.isError ? undefined : status.data,
        statusPending: !status || status.isPending,
        devices: deviceList?.data,
        fetchedAt: status?.dataUpdatedAt || Date.now(),
      };
    }),
  );

  const devicesPending = computed(() =>
    keys.value.some((_apiKey, index) => devices.value[index]?.isPending ?? true),
  );

  return { keysQuery, snapshots, devicesPending };
};
