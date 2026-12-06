import { format, formatDistanceStrict, isSameDay, subDays } from "date-fns";
import { countOf, formatCount } from "@/utils/count";
import type { BadgeVariants } from "@/components/ui/badge";
import { updateHint } from "./deviceUpdateHint";

export type KeyHealth =
  | "not-used"
  | "syncing"
  | "stalled"
  | "failed"
  | "cancelled"
  | "in-sync"
  | "unavailable";

export type BadgeTone = NonNullable<BadgeVariants["variant"]>;
export type StateTone = Extract<BadgeTone, "good" | "attention" | "info">;

export interface DeviceState {
  readonly label: string;
  readonly tone: StateTone;
  readonly title?: string;
}

export type DeviceDetail =
  | { readonly kind: "id"; readonly id: string }
  | { readonly kind: "note"; readonly text: string };

export interface SummaryParts {
  readonly before: string;
  readonly time: string | null;
  readonly after: string;
}

export interface BackupSchedule {
  readonly isUpdating: boolean;
  readonly dueIn: string | null;
  readonly isFirstPending: boolean;
  readonly intervalMinutes: number | null;
}

export const LEGACY_DEVICE_ID = "legacy";
export const STALE_SYNC_MS = 30 * 60_000;

const MINUTE_MS = 60_000;
const FAST_POLL_MS = 5_000;
const RETRY_POLL_MS = 30_000;
const NAME_LIST = new Intl.ListFormat("en-US", { style: "long", type: "conjunction" });
const BYTE_UNITS = ["B", "KB", "MB", "GB"] as const;
const MASK = "•••• •••• ••••";

export const HEALTH_PILLS = {
  "in-sync": { label: "In sync", tone: "good" },
  syncing: { label: "Syncing", tone: "info" },
  stalled: { label: "Sync stalled", tone: "secondary" },
  failed: { label: "Last sync failed", tone: "attention" },
  cancelled: { label: "Last sync cancelled", tone: "secondary" },
  "not-used": { label: "Not used yet", tone: "secondary" },
  unavailable: { label: "Status unavailable", tone: "secondary" },
} as const satisfies Record<KeyHealth, { label: string; tone: BadgeTone }>;

export const formatBytes = (bytes: number): string => {
  if (!bytes) return "0 B";
  const unit = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), BYTE_UNITS.length - 1);
  return `${(bytes / Math.pow(1024, unit)).toFixed(unit === 0 ? 0 : 1)} ${BYTE_UNITS[unit]}`;
};

export const formatBackupTime = (iso: string): string =>
  format(new Date(iso), "d MMMM yyyy 'at' HH:mm");

export const backupTimeLabel = (iso: string, now: number): string => {
  const date = new Date(iso);
  if (isSameDay(date, now)) return format(date, "'Today at' HH:mm");
  if (isSameDay(date, subDays(now, 1))) return format(date, "'Yesterday at' HH:mm");
  return formatBackupTime(iso);
};

export const maskKey = (key: string): string => `${MASK} ${key.slice(-4)}`;

export const keyEnding = (key: string): string => key.slice(-4);

const isStaleRun = (status: SyncStatus, now: number): boolean => {
  const startedAt = status.last_event_at ? Date.parse(status.last_event_at) : Number.NaN;
  return Number.isFinite(startedAt) && now - startedAt > STALE_SYNC_MS;
};

export const keyHealth = (status: SyncStatus | null | undefined, now: number): KeyHealth => {
  if (status === undefined) return "unavailable";
  if (status === null) return "not-used";
  if ((status.syncing ?? 0) > 0) return "syncing";
  switch (status.last_status) {
    case "running":
      return isStaleRun(status, now) ? "stalled" : "syncing";
    case "error":
      return "failed";
    case "cancelled":
      return "cancelled";
    case "success":
    case "":
      return status.last_synced_at || status.last_event_at ? "in-sync" : "not-used";
    default:
      return "unavailable";
  }
};

export const statusRefetchInterval = (
  status: SyncStatus | null | undefined,
  loadFailed: boolean,
  now: number,
): number | false => {
  if (loadFailed) return RETRY_POLL_MS;
  if (!status) return MINUTE_MS;
  if (status.last_status === "running" && !isStaleRun(status, now)) return FAST_POLL_MS;
  if ((status.syncing ?? 0) > 0) return FAST_POLL_MS;
  if (!status.payload_due_at) return MINUTE_MS;
  const untilDue = Date.parse(status.payload_due_at) - now;
  return untilDue > 0 ? Math.min(untilDue, MINUTE_MS) : FAST_POLL_MS;
};

const fromDevice = (name: string): string => (name ? ` from ${name}` : "");

export const statusSummary = (
  status: SyncStatus | null | undefined,
  health: KeyHealth,
  devices: readonly SyncDevice[],
): SummaryParts => {
  const sentence = (before: string): SummaryParts => ({ before, time: null, after: "" });
  if (health === "unavailable" || !status) {
    return health === "unavailable"
      ? sentence("Could not load the status. Retrying.")
      : sentence("Connect a device to start syncing.");
  }
  const device = shownDeviceName(status.last_device, devices);
  switch (health) {
    case "not-used":
      return sentence("Connect a device to start syncing.");
    case "syncing":
      if (status.last_status !== "running") return sentence("Syncing now");
      return status.last_event_at
        ? { before: "Sync started ", time: status.last_event_at, after: fromDevice(device) }
        : sentence(`Syncing now${fromDevice(device)}`);
    case "stalled":
      return {
        before: "A sync started ",
        time: status.last_event_at,
        after: `${fromDevice(device)} and did not finish`,
      };
    case "failed":
      return status.last_event_at
        ? { before: `${device || "A device"} tried to sync `, time: status.last_event_at, after: "" }
        : sentence("The last sync failed");
    case "cancelled":
    case "in-sync":
      return status.last_synced_at
        ? { before: "Last synced ", time: status.last_synced_at, after: fromDevice(device) }
        : sentence("Nothing uploaded yet");
  }
};

export const failureMessage = (status: SyncStatus | null | undefined, health: KeyHealth): string =>
  health === "failed" ? (status?.last_message ?? "") : "";

export const libraryCounts = (
  status: SyncStatus | null | undefined,
): { manga: string; rest: string } | null => {
  if (!status || ((status.manga_count ?? 0) === 0 && (status.category_count ?? 0) === 0)) return null;
  return {
    manga: countOf(status.manga_count ?? 0, "manga", "manga"),
    rest: `${countOf(status.chapter_count ?? 0, "chapter", "chapters")} · ${countOf(status.category_count ?? 0, "category", "categories")}`,
  };
};

export const deviceName = (device: SyncDevice): string => {
  if (device.display_name) return device.display_name;
  if (device.device_name) return device.device_name;
  if (device.device_id === LEGACY_DEVICE_ID) return "Legacy device";
  return device.device_id;
};

export const shownDeviceName = (reported: string, devices: readonly SyncDevice[]): string => {
  const shown = new Set(devices.filter((device) => device.device_name === reported).map(deviceName));
  const [only] = shown;
  return reported && shown.size === 1 && only ? only : reported;
};

export const appLine = (device: SyncDevice): string =>
  device.app_name ? `${device.app_name} ${device.app_version}`.trim() : "";

export const deviceDetail = (device: SyncDevice): DeviceDetail | null => {
  if (device.device_id === LEGACY_DEVICE_ID) {
    return { kind: "note", text: "Older apps without a device name share this row." };
  }
  return device.device_id === deviceName(device) ? null : { kind: "id", id: device.device_id };
};

const isEventOnlyV1Row = (device: SyncDevice): boolean =>
  device.protocol === "v1" && device.cursor === 0 && device.device_id !== LEGACY_DEVICE_ID;

export const deviceLag = (device: SyncDevice, seq: number | undefined): number | null => {
  if (seq === undefined || !device.protocol || isEventOnlyV1Row(device)) return null;
  return Math.max(0, seq - device.cursor);
};

const namedDeviceIsTaggedV1 = (devices: readonly SyncDevice[]): boolean =>
  devices.some((device) => device.device_id !== LEGACY_DEVICE_ID && device.protocol === "v1");

export const visibleDevices = (devices: readonly SyncDevice[]): SyncDevice[] =>
  namedDeviceIsTaggedV1(devices)
    ? devices.filter((device) => device.device_id !== LEGACY_DEVICE_ID)
    : [...devices];

export const deviceStates = (
  device: SyncDevice,
  devices: readonly SyncDevice[],
  seq: number | undefined,
  isSyncing = false,
): DeviceState[] => {
  const states: DeviceState[] = [];
  const hint = updateHint(device, devices);
  if (hint) states.push({ label: "Update the app", tone: "attention", title: hint });
  if (isSyncing) return [...states, { label: "Syncing now", tone: "info" }];
  const lag = deviceLag(device, seq);
  if (lag === 0) {
    states.push({ label: "Up to date", tone: "good" });
  } else if (lag !== null) {
    states.push({
      label: `${countOf(lag, "change", "changes")} behind`,
      tone: "attention",
      title: "Server changes this device has not downloaded yet.",
    });
  }
  return states;
};

export interface LagCounts {
  readonly upToDate: number;
  readonly behind: number;
}

export const deviceLagCounts = (devices: readonly SyncDevice[], seq: number | undefined): LagCounts => {
  const lags = devices.map((device) => deviceLag(device, seq));
  return {
    upToDate: lags.filter((lag) => lag === 0).length,
    behind: lags.filter((lag) => lag !== null && lag > 0).length,
  };
};

export const lagSummary = ({ upToDate, behind }: LagCounts): string =>
  [upToDate ? `${formatCount(upToDate)} up to date` : "", behind ? `${formatCount(behind)} behind` : ""]
    .filter(Boolean)
    .join(" · ");

export const deviceSummary = (devices: readonly SyncDevice[], seq: number | undefined): string =>
  lagSummary(deviceLagCounts(devices, seq));

export const olderMethodNotice = (
  status: SyncStatus | null | undefined,
  allDevices: readonly SyncDevice[],
): string | null => {
  const usesOlderMethod =
    status?.last_protocol === "v1" || allDevices.some((device) => device.protocol === "v1");
  if (!usesOlderMethod) return null;
  const named = visibleDevices(allDevices)
    .filter((device) => device.protocol === "v1" && device.device_id !== LEGACY_DEVICE_ID)
    .map(deviceName);
  if (named.length === 0) {
    return "A device on this key uses the older sync method, which stops working in SyncYomi 2.0.";
  }
  return named.length === 1
    ? `${named[0]} uses the older sync method, which stops working in SyncYomi 2.0.`
    : `${NAME_LIST.format(named)} use the older sync method, which stops working in SyncYomi 2.0.`;
};

export const namedList = (names: readonly string[]): string => NAME_LIST.format(names);

export const backupOrigin = (entry: SyncHistoryEntry): "device" | "server" =>
  entry.etag.startsWith("uuid=") ? "device" : "server";

export const backupSchedule = (
  status: SyncStatus | null | undefined,
  fetchedAt: number,
): BackupSchedule => {
  const dueAt = status?.payload_due_at ?? null;
  const dueTime = dueAt === null ? null : new Date(dueAt).getTime();
  const isUpdating = dueTime !== null && dueTime <= fetchedAt;
  const seconds = status?.payload_interval_seconds;
  return {
    isUpdating,
    dueIn:
      dueTime === null || isUpdating
        ? null
        : formatDistanceStrict(dueTime, fetchedAt, { addSuffix: true, roundingMethod: "ceil" }),
    isFirstPending: dueTime !== null && !status?.data_size,
    intervalMinutes: seconds ? Math.round(seconds / 60) : null,
  };
};

export const nextBackupProgress = (status: SyncStatus | null | undefined, now: number): number | null => {
  const dueAt = status?.payload_due_at ? Date.parse(status.payload_due_at) : Number.NaN;
  const intervalMs = (status?.payload_interval_seconds ?? 0) * 1000;
  if (!Number.isFinite(dueAt) || intervalMs <= 0) return null;
  return Math.min(1, Math.max(0, 1 - (dueAt - now) / intervalMs));
};

export const backupIntro = (status: SyncStatus | null | undefined): string => {
  const seconds = status?.payload_interval_seconds;
  const minutes = seconds ? Math.round(seconds / 60) : null;
  const cadence = minutes
    ? `Saved at most every ${countOf(minutes, "minute", "minutes")} after a change`
    : "Saved a few minutes after a change";
  const limit = status?.history_limit;
  return `${cadence}${limit ? `, keeping the last ${limit}` : ""}.`;
};

export const backupPendingNote = (schedule: BackupSchedule): string | null => {
  if (schedule.isUpdating) return "Saving a backup…";
  if (!schedule.dueIn) return null;
  return schedule.isFirstPending ? `First backup ${schedule.dueIn}` : `Next backup ${schedule.dueIn}`;
};

export const backupAnnouncement = (schedule: BackupSchedule): string => {
  if (!backupPendingNote(schedule)) return "";
  return schedule.isUpdating ? "Saving a backup" : "Backup pending";
};

export const backupEmptyText = (schedule: BackupSchedule): string => {
  if (schedule.isUpdating) return "Saving the first backup…";
  return schedule.dueIn ? `First backup ${schedule.dueIn}.` : "No backups yet.";
};

export const backupTile = (
  status: SyncStatus | null | undefined,
  schedule: BackupSchedule,
): { size: string; savedAt: string | null; next: string } => {
  const size = status?.data_size ?? 0;
  const saved = size > 0 && !schedule.isFirstPending;
  return {
    size: saved ? formatBytes(size) : "Not saved yet",
    savedAt: size > 0 ? (status?.data_updated_at ?? null) : null,
    next: schedule.isUpdating ? "saving now" : schedule.dueIn ? `next ${schedule.dueIn}` : "",
  };
};
