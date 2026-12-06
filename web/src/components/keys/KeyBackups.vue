<template>
  <section :aria-labelledby="headingId" class="flex flex-col border-t border-border px-4 pt-4 pb-3 sm:px-5">
    <h3 :id="headingId" class="text-[15px] font-semibold">Backups</h3>
    <p class="mt-0.5 mb-3 text-[13px] text-muted-foreground">{{ intro }}</p>
    <span class="sr-only" role="status">{{ announcement }}</span>

    <div
      v-if="pendingNote"
      class="mb-1 flex flex-col rounded-lg border border-dashed border-input px-3.5 py-3"
    >
      <span class="font-medium">{{ pendingNote }}</span>
      <span class="text-[13px] text-muted-foreground">
        Your last syncs are already saved and on your other devices. The backup catches up on its
        own.
      </span>
    </div>

    <div v-if="historyQuery.isLoading.value" aria-busy="true" class="flex flex-col gap-3 py-3">
      <span class="sr-only">Loading backups</span>
      <Skeleton class="h-10 w-full" />
      <Skeleton class="h-10 w-full" />
    </div>
    <p v-else-if="!history.length" class="py-3 text-muted-foreground">{{ emptyText }}</p>
    <template v-else>
      <ul :id="listId" class="divide-y divide-border">
        <li
          v-for="(entry, index) in shownBackups"
          :key="entry.id"
          class="flex flex-wrap items-center gap-x-4 gap-y-1 py-3"
        >
          <div class="flex min-w-0 flex-[1_1_240px] flex-col">
            <span class="flex flex-wrap items-center gap-1.5 font-medium">
              <RelativeTime class="first-letter:uppercase" :value="entry.created_at" />
              <Badge v-if="index === 0" class="bg-blue-100 text-blue-800 dark:bg-blue-950 dark:text-blue-300" variant="secondary">
                Current
              </Badge>
            </span>
            <span class="text-[13px] text-muted-foreground">
              {{ formatBytes(entry.size) }} ·
              {{ backupOrigin(entry) === "device" ? "uploaded by a device" : "built by the server" }}
            </span>
          </div>
          <div class="flex items-center gap-2">
            <a
              :aria-label="`Download the backup from ${formatBackupTime(entry.created_at)}`"
              :class="cn(buttonVariants({ variant: 'ghost' }), 'min-h-11 px-3 text-primary')"
              :href="APIClient.sync.downloadHistoryUrl(apiKey, entry.id)"
            >
              Download
            </a>
            <AlertDialog v-if="index > 0">
              <AlertDialogTrigger as-child>
                <Button
                  :aria-label="`Restore the backup from ${formatBackupTime(entry.created_at)}`"
                  class="min-h-11 px-3.5"
                  variant="outline"
                >
                  Restore
                </Button>
              </AlertDialogTrigger>
              <AlertDialogContent>
                <AlertDialogHeader>
                  <AlertDialogTitle>
                    Restore the backup from {{ formatBackupTime(entry.created_at) }}?
                  </AlertDialogTitle>
                  <AlertDialogDescription>
                    The library on the server is replaced with this backup. Your devices download
                    it on their next sync, and changes made since then are lost.
                  </AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                  <AlertDialogCancel class="min-h-11">Cancel</AlertDialogCancel>
                  <AlertDialogAction
                    :class="cn(buttonVariants({ variant: 'destructive' }), 'min-h-11')"
                    @click="restore.mutate(entry.id)"
                  >
                    Restore backup
                  </AlertDialogAction>
                </AlertDialogFooter>
              </AlertDialogContent>
            </AlertDialog>
          </div>
        </li>
      </ul>
      <Button
        v-if="olderCount > 0"
        :aria-controls="listId"
        :aria-expanded="showOlder"
        class="min-h-11 self-start px-0 text-primary"
        variant="link"
        @click="showOlder = !showOlder"
      >
        {{ showOlder ? "Hide older backups" : `Show ${countOf(olderCount, "older backup", "older backups")}` }}
      </Button>
    </template>
  </section>
</template>

<script lang="ts" setup>
import { computed, ref, useId, watch } from "vue";
import { useMutation, useQuery, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { cn } from "@/lib/utils";
import { APIClient } from "@/api/APIClient";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import RelativeTime from "./RelativeTime.vue";
import { syncStatusKey } from "./useKeyStatus";
import { backupOrigin, backupSchedule, countOf, formatBackupTime, formatBytes } from "./syncKeyModel";

const NEWEST_SHOWN = 3;

const props = defineProps<{
  apiKey: string;
  status: SyncStatus | null;
  fetchedAt: number;
}>();

const headingId = useId();
const listId = useId();
const queryClient = useQueryClient();
const showOlder = ref(false);

const historyQuery = useQuery({
  queryKey: ["syncHistory", props.apiKey],
  queryFn: () => APIClient.sync.history(props.apiKey),
  retry: false,
  refetchOnWindowFocus: false,
});

const history = computed(() => historyQuery.data.value ?? []);
const olderCount = computed(() => Math.max(0, history.value.length - NEWEST_SHOWN));
const shownBackups = computed(() =>
  showOlder.value ? history.value : history.value.slice(0, NEWEST_SHOWN),
);

const schedule = computed(() => backupSchedule(props.status, props.fetchedAt));

const intro = computed(() => {
  const minutes = schedule.value.intervalMinutes;
  const cadence = minutes
    ? `saved at most every ${countOf(minutes, "minute", "minutes")} after something changes`
    : "saved a few minutes after something changes";
  const limit = props.status?.history_limit;
  const kept = limit ? ` The last ${limit} are kept.` : "";
  return `A full copy of this library, ${cadence}.${kept}`;
});

const pendingNote = computed(() => {
  const { isUpdating, dueIn, isFirstPending } = schedule.value;
  if (isUpdating) return "Updating the backup now…";
  if (!dueIn) return null;
  return isFirstPending ? `First backup ${dueIn}` : `Next backup ${dueIn}`;
});

const announcement = computed(() => {
  if (!pendingNote.value) return "";
  return schedule.value.isUpdating ? "Updating the backup" : "A backup update is pending";
});

const emptyText = computed(() => {
  const { isUpdating, dueIn } = schedule.value;
  if (isUpdating) return "The first backup is being saved now…";
  return dueIn ? `The first backup is saved ${dueIn}.` : "No backups yet.";
});

watch(
  () => props.status?.payload_due_at ?? null,
  (dueAt, previous) => {
    if (previous && dueAt !== previous) {
      void queryClient.invalidateQueries({ queryKey: ["syncHistory", props.apiKey] });
    }
  },
);

const restore = useMutation({
  mutationFn: (id: number) => APIClient.sync.restore(props.apiKey, id),
  onSuccess: () => {
    void queryClient.invalidateQueries({ queryKey: syncStatusKey(props.apiKey) });
    void queryClient.invalidateQueries({ queryKey: ["syncHistory", props.apiKey] });
    void queryClient.invalidateQueries({ queryKey: ["syncDevices", props.apiKey] });
    toast.success("Backup restored. Your devices download it on their next sync.");
  },
  onError: () => {
    toast.error("Could not restore the backup. Try again.");
  },
});
</script>
