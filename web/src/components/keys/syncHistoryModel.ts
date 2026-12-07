import { countOf } from "@/utils/count";
import { explainFailure } from "./syncFailure";

export const SYNC_LOG_FILTERS = [
  { value: "all", label: "All" },
  { value: "changes", label: "With changes" },
  { value: "failed", label: "Failed" },
] as const satisfies readonly { value: SyncLogFilter; label: string }[];

const DETAIL_COUNTS = [
  { field: "chapters_read", one: "chapter read", other: "chapters read" },
  { field: "manga_added", one: "manga added", other: "manga added" },
  { field: "manga_removed", one: "manga removed", other: "manga removed" },
  { field: "chapters_added", one: "chapter added", other: "chapters added" },
  { field: "categories_added", one: "category added", other: "categories added" },
  { field: "categories_renamed", one: "category renamed", other: "categories renamed" },
  { field: "categories_removed", one: "category removed", other: "categories removed" },
] as const satisfies readonly { field: keyof SyncChanges; one: string; other: string }[];

const DETAIL_SEPARATOR = " · ";
const SECOND_MS = 1000;
const MINUTE_MS = 60_000;

export const isSyncLogFilter = (value: unknown): value is SyncLogFilter =>
  SYNC_LOG_FILTERS.some((filter) => filter.value === value);

export const syncDeviceLabel = (entry: SyncLogEntry): string => entry.device_name.trim() || "A device";

const changeTotal = ({ changes }: SyncLogEntry): number =>
  changes.manga_added +
  changes.manga_changed +
  changes.manga_removed +
  changes.chapters_added +
  changes.chapters_changed +
  changes.chapters_removed +
  changes.categories_added +
  changes.categories_changed +
  changes.categories_removed +
  changes.history_changed +
  changes.other_changed;

const hasMerged = (entry: SyncLogEntry): boolean =>
  entry.uploaded_items > 0 || entry.sent_items > 0 || entry.bytes_received > 0 || changeTotal(entry) > 0;

const failureSentence = (entry: SyncLogEntry): string => {
  const explanation = explainFailure(entry.message, syncDeviceLabel(entry));
  return explanation.kind === "unknown" ? "could not sync" : `could not sync: ${explanation.summary}`;
};

export const syncSentence = (entry: SyncLogEntry): string => {
  switch (entry.status) {
    case "failed":
    case "error":
      return failureSentence(entry);
    case "cancelled":
      return "cancelled the sync";
    case "unreported":
      if (!hasMerged(entry)) return "did not finish";
      break;
    case "success":
      break;
  }
  if (entry.kind === "full" && entry.uploaded_items === 0 && entry.sent_items > 0) return "downloaded the whole library";
  if (entry.kind === "full" && entry.uploaded_items > 0) {
    return entry.status === "unreported" ? "uploaded part of its library" : "uploaded its whole library";
  }
  const sent = changeTotal(entry);
  if (sent > 0) return `sent ${countOf(sent, "change", "changes")}`;
  if (entry.sent_items > 0) return `received ${countOf(entry.sent_items, "change", "changes")}`;
  return "was already up to date";
};

const fullSyncNote = (entry: SyncLogEntry, listed: number): string | null => {
  if (entry.status !== "success" || entry.kind !== "full") return null;
  const changed = changeTotal(entry);
  if (changed >= entry.uploaded_items) return null;
  if (changed === 0) return "everything was already here";
  return listed > 0 ? "the rest was already here" : null;
};

export const syncDetail = (entry: SyncLogEntry): string => {
  const parts: string[] = DETAIL_COUNTS.filter(({ field }) => entry.changes[field] > 0).map(({ field, one, other }) =>
    countOf(entry.changes[field], one, other),
  );
  const note = fullSyncNote(entry, parts.length);
  if (note) parts.push(note);
  return parts.join(DETAIL_SEPARATOR);
};

export const formatSyncDuration = (milliseconds: number): string => {
  const duration = Math.max(0, milliseconds);
  if (duration < SECOND_MS) return `${Math.round(duration)} ms`;
  if (duration < MINUTE_MS) return `${(Math.floor(duration / 100) / 10).toFixed(1)} s`;
  const minutes = Math.floor(duration / MINUTE_MS);
  const seconds = Math.floor((duration % MINUTE_MS) / SECOND_MS);
  return seconds > 0 ? `${minutes} min ${seconds} s` : `${minutes} min`;
};

export const hasOlderMethodDevice = (devices: readonly SyncDevice[]): boolean =>
  devices.some((device) => device.protocol === "v1");

export const hasOnlyOlderMethodDevices = (devices: readonly SyncDevice[]): boolean =>
  devices.length > 0 && devices.every((device) => device.protocol === "v1");

export const syncHistoryEmptyText = (filter: SyncLogFilter): string =>
  filter === "all" ? "No syncs yet." : "No matching syncs.";

export const syncActivityStamp = (status: SyncStatus | null | undefined): string | undefined => {
  if (status === undefined) return undefined;
  return [status?.last_event_at, status?.last_synced_at, status?.seq].join("|");
};

export const hasNewSyncHistory = (
  previous: SyncStatus | null | undefined,
  current: SyncStatus | null | undefined,
): boolean => {
  if (previous === undefined) return false;
  const running = current?.syncing ?? 0;
  if (running < (previous?.syncing ?? 0)) return true;
  return running === 0 && syncActivityStamp(current) !== syncActivityStamp(previous);
};
