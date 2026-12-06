<template>
  <div class="flex flex-col border-t border-border px-4 pt-4 pb-3 sm:px-5">
    <h3 class="text-[15px] font-semibold">Backups</h3>
    <p class="mt-0.5 mb-3 text-[13px] text-muted-foreground">{{ backupIntro(status) }}</p>
    <span class="sr-only" role="status">{{ backupAnnouncement(schedule) }}</span>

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

    <div v-if="history.isLoading.value" aria-busy="true" class="flex flex-col gap-3 py-3">
      <span class="sr-only">Loading backups</span>
      <Skeleton class="h-10 w-full" />
      <Skeleton class="h-10 w-full" />
    </div>
    <p v-else-if="!entries.length" class="py-3 text-muted-foreground">
      {{ backupEmptyText(schedule) }}
    </p>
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
              <Badge
                v-if="index === 0"
                class="bg-blue-100 text-blue-800 dark:bg-blue-950 dark:text-blue-300"
                variant="secondary"
              >
                Current
              </Badge>
            </span>
            <span class="text-[13px] text-muted-foreground">
              {{ formatBackupTime(entry.created_at) }} · {{ formatBytes(entry.size) }} ·
              {{ backupOrigin(entry) === "device" ? "uploaded by a device" : "built by the server" }}
            </span>
          </div>
          <div class="flex items-center gap-2">
            <a
              :aria-label="`Download the backup from ${formatBackupTime(entry.created_at)}`"
              :class="cn(buttonVariants({ variant: 'ghost' }), 'min-h-11 px-3 text-link')"
              :href="APIClient.sync.downloadHistoryUrl(keyValue, entry.id)"
            >
              Download
            </a>
            <Button
              v-if="index > 0"
              :aria-label="`Restore the backup from ${formatBackupTime(entry.created_at)}`"
              class="min-h-11 px-3.5"
              variant="outline"
              @click="askToRestore(entry, $event)"
            >
              Restore
            </Button>
          </div>
        </li>
      </ul>
      <Button
        v-if="olderCount > 0"
        :aria-controls="listId"
        :aria-expanded="showOlder"
        class="min-h-11 self-start px-0 text-link"
        variant="link"
        @click="showOlder = !showOlder"
      >
        {{ showOlder ? "Hide older backups" : `Show ${countOf(olderCount, "older backup", "older backups")}` }}
      </Button>
    </template>

    <ConfirmDialog
      v-model:open="confirmOpen"
      confirm-label="Restore backup"
      description="The library on the server is replaced with this backup. Your devices download it on their next sync, and changes made since then are lost."
      pending-label="Restoring…"
      :pending="restore.isPending.value"
      :title="target ? `Restore the backup from ${formatBackupTime(target.created_at)}?` : ''"
      @close-auto-focus="restoreFocus"
      @confirm="target && restore.mutate(target.id)"
    />
  </div>
</template>

<script lang="ts" setup>
import { computed, ref, useId, watch } from "vue";
import { useMutation, useQuery, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { cn } from "@/lib/utils";
import { focusElement } from "@/lib/focus";
import { countOf } from "@/utils/count";
import { APIClient } from "@/api/APIClient";
import { historyQuery, syncKeys } from "@/api/syncQueries";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import RelativeTime from "@/components/common/RelativeTime.vue";
import {
  backupAnnouncement,
  backupEmptyText,
  backupIntro,
  backupOrigin,
  backupPendingNote,
  backupSchedule,
  formatBackupTime,
  formatBytes,
} from "./syncKeyModel";

const NEWEST_SHOWN = 3;

const props = defineProps<{
  keyValue: string;
  status: SyncStatus | null | undefined;
  fetchedAt: number;
}>();

const listId = useId();
const queryClient = useQueryClient();
const showOlder = ref(false);
const confirmOpen = ref(false);
const target = ref<SyncHistoryEntry | null>(null);
let returnTo: Element | null = null;

const history = useQuery(historyQuery(props.keyValue));
const entries = computed(() => history.data.value ?? []);
const olderCount = computed(() => Math.max(0, entries.value.length - NEWEST_SHOWN));
const shownBackups = computed(() =>
  showOlder.value ? entries.value : entries.value.slice(0, NEWEST_SHOWN),
);

const schedule = computed(() => backupSchedule(props.status, props.fetchedAt));
const pendingNote = computed(() => backupPendingNote(schedule.value));

watch(
  () => props.status?.payload_due_at ?? null,
  (dueAt, previous) => {
    if (previous && dueAt !== previous) {
      void queryClient.invalidateQueries({ queryKey: syncKeys.history(props.keyValue) });
    }
  },
);

const askToRestore = (entry: SyncHistoryEntry, event: MouseEvent) => {
  target.value = entry;
  returnTo = event.currentTarget instanceof Element ? event.currentTarget : null;
  confirmOpen.value = true;
};

const restoreFocus = (event: Event) => {
  event.preventDefault();
  focusElement(returnTo);
};

const restore = useMutation({
  mutationFn: (id: number) => APIClient.sync.restore(props.keyValue, id),
  onSuccess: () => {
    void queryClient.invalidateQueries({ queryKey: syncKeys.status(props.keyValue) });
    void queryClient.invalidateQueries({ queryKey: syncKeys.history(props.keyValue) });
    void queryClient.invalidateQueries({ queryKey: syncKeys.devices(props.keyValue) });
    toast.success("Backup restored. Your devices download it on their next sync.");
  },
  onError: () => {
    toast.error("Could not restore the backup. Try again.");
  },
  onSettled: () => {
    confirmOpen.value = false;
  },
});
</script>
