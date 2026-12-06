<template>
  <div class="flex flex-col border-t border-border">
    <div class="flex flex-col px-4 pt-4 pb-1 sm:px-6">
      <h3 class="text-sm leading-snug font-semibold">Backups</h3>
      <p class="mt-1 mb-3 text-muted-foreground">{{ backupIntro(status) }}</p>
      <span class="sr-only" role="status">{{ backupAnnouncement(schedule) }}</span>

      <Alert v-if="pendingNote" class="p-4" role="note">
        <ClockIcon aria-hidden="true" />
        <AlertTitle class="line-clamp-none">{{ pendingNote }}</AlertTitle>
        <AlertDescription>
          Your recent syncs are already saved and on your devices.
        </AlertDescription>
      </Alert>

      <div v-if="history.isLoading.value" aria-busy="true" class="flex flex-col gap-3 py-3">
        <span class="sr-only">Loading backups</span>
        <Skeleton class="h-10 w-full" />
        <Skeleton class="h-10 w-full" />
      </div>
      <p v-else-if="!entries.length" class="py-3 text-muted-foreground">
        {{ pendingNote ? "No backups yet." : backupEmptyText(schedule) }}
      </p>
      <ul v-else :id="listId" class="flex flex-col">
        <Item
          v-for="(entry, index) in shownBackups"
          :key="entry.id"
          as="li"
          class="gap-x-4 gap-y-2 rounded-none px-0 not-first:border-t-border"
          size="sm"
        >
          <ItemMedia variant="icon">
            <ArchiveIcon aria-hidden="true" />
          </ItemMedia>
          <ItemContent class="min-w-0 basis-60">
            <ItemTitle class="flex-wrap">
              <time :datetime="entry.created_at" :title="formatBackupTime(entry.created_at)"
                >{{ backupTimeLabel(entry.created_at, fetchedAt) }}</time
              >
              <Badge v-if="index === 0" variant="info">Current</Badge>
            </ItemTitle>
            <ItemDescription class="line-clamp-none">
              {{ formatBytes(entry.size) }} ·
              {{ backupOrigin(entry) === "device" ? "from a device" : "from the server" }}
            </ItemDescription>
          </ItemContent>
          <ItemActions class="flex-wrap">
            <Button as-child class="min-h-11 px-2" variant="link">
              <a
                :aria-label="`Download the backup from ${formatBackupTime(entry.created_at)}`"
                :href="APIClient.sync.downloadHistoryUrl(keyValue, entry.id)"
              >
                Download
              </a>
            </Button>
            <Button
              v-if="index > 0"
              :aria-label="`Restore the backup from ${formatBackupTime(entry.created_at)}`"
              class="min-h-11 px-4"
              variant="outline"
              @click="askToRestore(entry, $event)"
            >
              Restore
            </Button>
          </ItemActions>
        </Item>
      </ul>
    </div>

    <div v-if="olderCount > 0" class="border-t border-border px-4 py-3 sm:px-6">
      <Button
        :aria-controls="listId"
        :aria-expanded="showOlder"
        class="min-h-11 px-0"
        variant="link"
        @click="showOlder = !showOlder"
      >
        {{ showOlder ? "Hide older backups" : `Show ${countOf(olderCount, "older backup", "older backups")}` }}
      </Button>
    </div>

    <ConfirmDialog
      v-model:open="confirmOpen"
      confirm-label="Restore backup"
      description="The library on the server is replaced, and changes since this backup are lost."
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
import { focusElement } from "@/lib/focus";
import { countOf } from "@/utils/count";
import { APIClient } from "@/api/APIClient";
import { historyQuery, syncKeys } from "@/api/syncQueries";
import { ArchiveIcon, ClockIcon } from "@lucide/vue";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Item, ItemActions, ItemContent, ItemDescription, ItemMedia, ItemTitle } from "@/components/ui/item";
import { Skeleton } from "@/components/ui/skeleton";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import {
  backupAnnouncement,
  backupEmptyText,
  backupIntro,
  backupOrigin,
  backupPendingNote,
  backupSchedule,
  backupTimeLabel,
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
    toast.success("Backup restored");
  },
  onError: () => {
    toast.error("Could not restore the backup. Try again.");
  },
  onSettled: () => {
    confirmOpen.value = false;
  },
});
</script>
