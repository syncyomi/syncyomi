import {
  infiniteQueryOptions,
  keepPreviousData,
  queryOptions,
  type InfiniteData,
  type QueryClient,
} from "@tanstack/vue-query";
import { APIClient } from "@/api/APIClient";
import { ApiError } from "@/api/ApiError";
import { statusRefetchInterval } from "@/components/keys/syncKeyModel";

const NOT_FOUND = 404;

export const syncKeys = {
  apiKeys: () => ["apiKeys"] as const,
  status: (key: string) => ["syncStatus", key] as const,
  devices: (key: string) => ["syncDevices", key] as const,
  history: (key: string) => ["syncHistory", key] as const,
  log: (key: string) => ["syncLog", key] as const,
  logPages: (key: string, filter: SyncLogFilter) => ["syncLog", key, filter] as const,
  progress: (key: string) => ["syncProgress", key] as const,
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

const NEWEST_PAGE = 0;

export const syncLogQuery = (key: string, filter: SyncLogFilter) =>
  infiniteQueryOptions({
    queryKey: syncKeys.logPages(key, filter),
    queryFn: ({ pageParam }) =>
      APIClient.sync.log(key, pageParam === NEWEST_PAGE ? { filter } : { filter, before: pageParam }),
    initialPageParam: NEWEST_PAGE,
    getNextPageParam: (lastPage) => lastPage.next_before ?? undefined,
    placeholderData: keepPreviousData,
    retry: false,
    refetchOnWindowFocus: false,
  });

const MAX_RELOADED_LOG_PAGES = 5;

export const reloadSyncLog = (queryClient: QueryClient, key: string): Promise<void> => {
  queryClient.setQueriesData<InfiniteData<SyncLogPage, number>>({ queryKey: syncKeys.log(key) }, (loaded) =>
    loaded
      ? {
          pages: loaded.pages.slice(0, MAX_RELOADED_LOG_PAGES),
          pageParams: loaded.pageParams.slice(0, MAX_RELOADED_LOG_PAGES),
        }
      : loaded,
  );
  return queryClient.invalidateQueries({ queryKey: syncKeys.log(key) });
};

export const progressQuery = (key: string) =>
  queryOptions({
    queryKey: syncKeys.progress(key),
    queryFn: () => APIClient.sync.progress(key),
    retry: false,
    refetchOnWindowFocus: false,
  });
