import { computed, toValue, type MaybeRefOrGetter } from "vue";
import { queryOptions, useQuery } from "@tanstack/vue-query";
import { APIClient } from "@/api/APIClient";
import { configQuery } from "@/api/configQueries";
import { availableRelease, checksForUpdates } from "@/domain/updates";

export const UPDATES_KEY = ["updates"] as const;

export const latestReleaseQuery = (serverVersion: MaybeRefOrGetter<string | undefined>) =>
  queryOptions({
    queryKey: UPDATES_KEY,
    queryFn: () => APIClient.updates.getLatestRelease(),
    enabled: computed(() => checksForUpdates(toValue(serverVersion))),
    retry: false,
    refetchOnWindowFocus: false,
  });

export const updateStatusQuery = (serverVersion: MaybeRefOrGetter<string | undefined>) =>
  queryOptions({
    queryKey: [...UPDATES_KEY, "status"] as const,
    queryFn: () => APIClient.updates.getStatus(),
    enabled: computed(() => checksForUpdates(toValue(serverVersion))),
    retry: false,
    refetchOnWindowFocus: false,
  });

export const useAvailableRelease = () => {
  const { data: config } = useQuery(configQuery);
  const serverVersion = computed(() => config.value?.version);
  const latest = useQuery(latestReleaseQuery(serverVersion));
  return computed(() => availableRelease(latest.data.value, serverVersion.value));
};
