import { queryOptions } from "@tanstack/vue-query";
import { APIClient } from "@/api/APIClient";

export const NOTIFICATIONS_KEY = ["notifications"] as const;

export const notificationsQuery = queryOptions({
  queryKey: NOTIFICATIONS_KEY,
  queryFn: () => APIClient.notifications.getAll(),
  retry: false,
  refetchOnWindowFocus: false,
});
