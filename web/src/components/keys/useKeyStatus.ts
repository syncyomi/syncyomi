import { computed, type ComputedRef, type Ref } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { statusQuery } from "@/api/syncQueries";
import { keyHealth, type KeyHealth } from "./syncKeyModel";

export interface KeyStatus {
  readonly status: ComputedRef<SyncStatus | null | undefined>;
  readonly health: ComputedRef<KeyHealth>;
  readonly isLoading: Ref<boolean>;
  readonly fetchedAt: ComputedRef<number>;
}

export const useKeyStatus = (key: string): KeyStatus => {
  const query = useQuery(statusQuery(key));
  const fetchedAt = computed(() => query.dataUpdatedAt.value || Date.now());
  const status = computed(() => (query.isError.value ? undefined : query.data.value));

  return {
    status,
    health: computed(() => keyHealth(status.value, fetchedAt.value)),
    isLoading: query.isLoading,
    fetchedAt,
  };
};
