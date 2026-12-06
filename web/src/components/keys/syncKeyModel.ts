import { format, formatDistanceStrict } from "date-fns";

export type KeyHealth = "not-used" | "syncing" | "failed" | "cancelled" | "in-sync";

export const LEGACY_DEVICE_ID = "legacy";

const PLURAL_RULES = new Intl.PluralRules("en-US");
const NUMBER_FORMAT = new Intl.NumberFormat("en-US");
const BYTE_UNITS = ["B", "KB", "MB", "GB"] as const;
const MASK = "•••• •••• ••••";

const assertNever = (value: never): never => {
  throw new Error(`Unexpected value ${String(value)}`);
};

export const countOf = (count: number, one: string, other: string): string =>
  `${NUMBER_FORMAT.format(count)} ${PLURAL_RULES.select(count) === "one" ? one : other}`;

export const formatBytes = (bytes: number): string => {
  if (!bytes) return "0 B";
  const unit = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), BYTE_UNITS.length - 1);
  return `${(bytes / Math.pow(1024, unit)).toFixed(unit === 0 ? 0 : 1)} ${BYTE_UNITS[unit]}`;
};

export const formatBackupTime = (iso: string): string =>
  format(new Date(iso), "d MMMM yyyy 'at' HH:mm");

export const maskKey = (key: string): string => `${MASK} ${key.slice(-4)}`;

export const keyHealth = (status: SyncStatus | null): KeyHealth => {
  if (!status) return "not-used";
  switch (status.last_status) {
    case "running":
      return "syncing";
    case "error":
      return "failed";
    case "cancelled":
      return "cancelled";
    case "success":
    case "":
      return status.last_synced_at || status.last_event_at ? "in-sync" : "not-used";
    default:
      return assertNever(status.last_status);
  }
};

export const deviceName = (device: SyncDevice): string => {
  if (device.device_name) return device.device_name;
  if (device.device_id === LEGACY_DEVICE_ID) return "Legacy device";
  return device.device_id;
};

export const deviceDetail = (device: SyncDevice): string | undefined => {
  if (device.device_id === LEGACY_DEVICE_ID) {
    return "One or more older apps that do not name themselves share this row.";
  }
  if (device.device_name && device.device_id !== device.device_name) {
    return `ID: ${device.device_id}`;
  }
  return undefined;
};

/** A v1 row other than the legacy aggregate is tagged from events only, so its cursor of 0 is not real. */
export const deviceLag = (device: SyncDevice, seq: number | undefined): number | null => {
  if (seq === undefined || !device.protocol) return null;
  if (device.protocol === "v1" && device.cursor === 0 && device.device_id !== LEGACY_DEVICE_ID) {
    return null;
  }
  return Math.max(0, seq - device.cursor);
};

/** The legacy row aggregates anonymous v1 uploads, so once a named device is tagged v1 it would list that device twice. */
export const visibleDevices = (devices: readonly SyncDevice[]): SyncDevice[] => {
  const namedLegacy = devices.some(
    (device) => device.device_id !== LEGACY_DEVICE_ID && device.protocol === "v1",
  );
  return namedLegacy
    ? devices.filter((device) => device.device_id !== LEGACY_DEVICE_ID)
    : [...devices];
};

export const usesOlderSyncMethod = (
  status: SyncStatus | null,
  devices: readonly SyncDevice[],
): boolean => status?.last_protocol === "v1" || devices.some((device) => device.protocol === "v1");

export const backupOrigin = (entry: SyncHistoryEntry): "device" | "server" =>
  entry.etag.startsWith("uuid=") ? "device" : "server";

export interface BackupSchedule {
  readonly isUpdating: boolean;
  readonly dueIn: string | null;
  readonly isFirstPending: boolean;
  readonly intervalMinutes: number | null;
}

export const backupSchedule = (status: SyncStatus | null, fetchedAt: number): BackupSchedule => {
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
