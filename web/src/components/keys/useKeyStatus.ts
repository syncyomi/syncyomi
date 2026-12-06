import { computed, type ComputedRef, type Ref } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { APIClient } from "@/api/APIClient";

const MINUTE_MS = 60_000;
const UPDATE_POLL_MS = 5_000;

export interface KeyStatus {
  readonly status: ComputedRef<SyncStatus | null>;
  readonly isLoading: Ref<boolean>;
  readonly fetchedAt: ComputedRef<number>;
}

export const syncStatusKey = (apiKey: string) => ["syncStatus", apiKey] as const;

export const useKeyStatus = (apiKey: string): KeyStatus => {
  const query = useQuery({
    queryKey: syncStatusKey(apiKey),
    queryFn: () => APIClient.sync.status(apiKey).catch(() => null),
    retry: false,
    refetchOnWindowFocus: false,
    refetchInterval: (current) => {
      const dueAt = current.state.data?.payload_due_at;
      if (!dueAt) return false;
      const untilDue = new Date(dueAt).getTime() - Date.now();
      return untilDue > 0 ? Math.min(untilDue, MINUTE_MS) : UPDATE_POLL_MS;
    },
  });

  return {
    status: computed(() => query.data.value ?? null),
    isLoading: query.isLoading,
    fetchedAt: computed(() => query.dataUpdatedAt.value || Date.now()),
  };
};
