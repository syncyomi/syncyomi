import { queryOptions } from "@tanstack/vue-query";
import { APIClient } from "@/api/APIClient";

export const changelogKeys = {
  all: () => ["changelog"] as const,
};

export const changelogQuery = queryOptions({
  queryKey: changelogKeys.all(),
  queryFn: () => APIClient.changelog.get(),
  retry: false,
  refetchOnWindowFocus: false,
  staleTime: Number.POSITIVE_INFINITY,
});
