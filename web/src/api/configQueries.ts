import { queryOptions } from "@tanstack/vue-query";
import { APIClient } from "@/api/APIClient";

export const CONFIG_KEY = ["config"] as const;

export const configQuery = queryOptions({
  queryKey: CONFIG_KEY,
  queryFn: () => APIClient.config.get(),
  retry: false,
  refetchOnWindowFocus: false,
});
