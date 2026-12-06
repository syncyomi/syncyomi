import { queryOptions } from "@tanstack/vue-query";
import { APIClient } from "@/api/APIClient";
import { ApiError } from "@/api/ApiError";
import { statusRefetchInterval } from "@/components/keys/syncKeyModel";

const NOT_FOUND = 404;

export const syncKeys = {
  apiKeys: () => ["apiKeys"] as const,
  status: (key: string) => ["syncStatus", key] as const,
  devices: (key: string) => ["syncDevices", key] as const,
  history: (key: string) => ["syncHistory", key] as const,
};

export const fetchStatusOrNull = async (key: string): Promise<SyncStatus | null> => {
  try {
    return await APIClient.sync.status(key);
  } catch (error) {
    if (error instanceof ApiError && error.status === NOT_FOUND) return null;
    throw error;
  }
};

export const apiKeysQuery = queryOptions({
  queryKey: syncKeys.apiKeys(),
  queryFn: () => APIClient.apikeys.getAll(),
  retry: false,
  refetchOnWindowFocus: false,
});

export const statusQuery = (key: string) =>
  queryOptions({
    queryKey: syncKeys.status(key),
    queryFn: () => fetchStatusOrNull(key),
    retry: false,
    refetchOnWindowFocus: false,
    refetchInterval: (query) =>
      statusRefetchInterval(query.state.data, query.state.status === "error", Date.now()),
  });

export const devicesQuery = (key: string) =>
  queryOptions({
    queryKey: syncKeys.devices(key),
    queryFn: () => APIClient.sync.devices(key),
    retry: false,
    refetchOnWindowFocus: false,
  });

export const historyQuery = (key: string) =>
  queryOptions({
    queryKey: syncKeys.history(key),
    queryFn: () => APIClient.sync.history(key),
    retry: false,
    refetchOnWindowFocus: false,
  });
