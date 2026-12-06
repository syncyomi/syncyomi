import { explainFailure } from "@/components/keys/syncFailure";
import { countOf } from "@/utils/count";
import {
  STALE_SYNC_MS,
  backupSchedule,
  deviceLagCounts,
  deviceName,
  keyHealth,
  lagSummary,
  visibleDevices,
  type BackupSchedule,
  type KeyHealth,
} from "@/components/keys/syncKeyModel";

export interface KeySnapshot {
  readonly apiKey: APIKey;
  readonly status: SyncStatus | null | undefined;
  readonly statusPending: boolean;
  readonly devices: readonly SyncDevice[] | undefined;
  readonly fetchedAt: number;
}

export type OverviewStage =
  | { readonly kind: "loading" }
  | { readonly kind: "create-key" }
  | { readonly kind: "connect-device"; readonly apiKey: APIKey }
  | { readonly kind: "overview" };

export type AttentionItem =
  | { readonly kind: "failed"; readonly apiKey: APIKey; readonly at: string | null; readonly summary: string }
  | { readonly kind: "unavailable"; readonly apiKey: APIKey };

export interface LatestSync {
  readonly at: string;
  readonly device: string;
  readonly keyName: string;
}

export interface DeviceTotals {
  readonly count: number;
  readonly summary: string;
}

export interface LibraryTotals {
  readonly manga: number;
  readonly keysInUse: number;
}

export interface BackupTotals {
  readonly bytes: number;
  readonly keys: number;
  readonly next: string;
}

export interface ActivityLine {
  readonly id: number;
  readonly text: string;
  readonly at: string;
  readonly detail: string;
  readonly failed: boolean;
}

const ACTIVITY_LIMIT = 8;

const createdTime = (apiKey: APIKey): number => new Date(apiKey.created_at).getTime() || 0;

const timeOf = (iso: string | null | undefined): number => (iso ? Date.parse(iso) : Number.NaN);

const loadedStatuses = (snapshots: readonly KeySnapshot[]) =>
  snapshots.flatMap((snapshot) => (snapshot.status ? [{ snapshot, status: snapshot.status }] : []));

export const overviewStage = (snapshots: readonly KeySnapshot[]): OverviewStage => {
  if (snapshots.length === 0) return { kind: "create-key" };
  if (snapshots.some((snapshot) => snapshot.status)) return { kind: "overview" };
  if (snapshots.some((snapshot) => snapshot.statusPending)) return { kind: "loading" };
  if (snapshots.some((snapshot) => snapshot.status === undefined)) return { kind: "overview" };
  const newest = snapshots.reduce((latest, snapshot) =>
    createdTime(snapshot.apiKey) > createdTime(latest.apiKey) ? snapshot : latest,
  );
  return { kind: "connect-device", apiKey: newest.apiKey };
};

export const attentionItems = (snapshots: readonly KeySnapshot[], now: number): AttentionItem[] =>
  snapshots.flatMap((snapshot): AttentionItem[] => {
    if (snapshot.statusPending) return [];
    const health = keyHealth(snapshot.status, now);
    if (health === "unavailable") return [{ kind: "unavailable", apiKey: snapshot.apiKey }];
    if (health !== "failed" || !snapshot.status) return [];
    const { last_message, last_device, last_event_at } = snapshot.status;
    return [
      {
        kind: "failed",
        apiKey: snapshot.apiKey,
        at: last_event_at,
        summary: explainFailure(last_message, last_device).summary,
      },
    ];
  });

const lastUploader = (status: SyncStatus): string =>
  status.last_status === "success" || status.last_status === "" ? status.last_device : "";

export const latestSync = (snapshots: readonly KeySnapshot[]): LatestSync | null => {
  let latest: LatestSync | null = null;
  for (const { snapshot, status } of loadedStatuses(snapshots)) {
    const at = status.last_synced_at;
    if (!at || !Number.isFinite(timeOf(at))) continue;
    if (latest === null || timeOf(at) > timeOf(latest.at)) {
      latest = { at, device: lastUploader(status), keyName: snapshot.apiKey.name };
    }
  }
  return latest;
};

export const deviceTotals = (snapshots: readonly KeySnapshot[]): DeviceTotals | null => {
  let count = 0;
  let upToDate = 0;
  let behind = 0;
  for (const snapshot of snapshots) {
    if (!snapshot.devices) return null;
    const shown = visibleDevices(snapshot.devices);
    const lags = deviceLagCounts(shown, snapshot.status?.seq);
    count += shown.length;
    upToDate += lags.upToDate;
    behind += lags.behind;
  }
  return { count, summary: lagSummary({ upToDate, behind }) };
};

export const libraryTotals = (snapshots: readonly KeySnapshot[]): LibraryTotals | null => {
  const counted = loadedStatuses(snapshots).filter(({ status }) => (status.manga_count ?? 0) > 0);
  if (counted.length === 0) return null;
  return {
    manga: counted.reduce((sum, { status }) => sum + (status.manga_count ?? 0), 0),
    keysInUse: counted.length,
  };
};

const soonestSchedule = (snapshots: readonly KeySnapshot[], now: number): BackupSchedule | null => {
  const soonest = loadedStatuses(snapshots)
    .filter(({ status }) => Number.isFinite(timeOf(status.payload_due_at)))
    .toSorted((a, b) => timeOf(a.status.payload_due_at) - timeOf(b.status.payload_due_at))[0];
  return soonest ? backupSchedule(soonest.status, now) : null;
};

const nextBackup = (snapshots: readonly KeySnapshot[], now: number): string => {
  const schedule = soonestSchedule(snapshots, now);
  if (schedule?.isUpdating) return "updating now";
  return schedule?.dueIn ? `next ${schedule.dueIn}` : "";
};

export const firstBackupNote = (snapshots: readonly KeySnapshot[], now: number): string => {
  const schedule = soonestSchedule(snapshots, now);
  if (schedule?.isUpdating) return "The first is being saved now.";
  return schedule?.dueIn ? `The first is saved ${schedule.dueIn}.` : "The first is saved a few minutes after a sync.";
};

export const backupTotals = (snapshots: readonly KeySnapshot[], now: number): BackupTotals | null => {
  const stored = loadedStatuses(snapshots).filter(({ status }) => status.data_size > 0);
  if (stored.length === 0) return null;
  return {
    bytes: stored.reduce((sum, { status }) => sum + status.data_size, 0),
    keys: stored.length,
    next: nextBackup(snapshots, now),
  };
};

export const keyRowDetail = (snapshot: KeySnapshot, health: KeyHealth): string => {
  const devices = snapshot.devices ? visibleDevices(snapshot.devices) : [];
  if (health === "not-used" && devices.length === 0) return "No device has used it";
  const manga = snapshot.status?.manga_count ?? 0;
  return [
    snapshot.devices ? countOf(devices.length, "device", "devices") : "",
    manga > 0 ? countOf(manga, "manga", "manga") : "",
  ]
    .filter(Boolean)
    .join(" · ");
};

const activityText = (device: SyncDevice, keyName: string, now: number): string => {
  const name = deviceName(device);
  switch (device.last_status) {
    case "success":
      return `${name} synced to ${keyName}`;
    case "error":
      return `${name} failed to sync to ${keyName}`;
    case "cancelled":
      return `${name} cancelled a sync to ${keyName}`;
    case "running":
      return now - timeOf(device.last_seen) > STALE_SYNC_MS
        ? `${name} started a sync to ${keyName} that did not finish`
        : `${name} is syncing to ${keyName}`;
    default:
      return `${name} connected to ${keyName}`;
  }
};

export const recentActivity = (snapshots: readonly KeySnapshot[], now: number): ActivityLine[] =>
  snapshots
    .flatMap((snapshot) =>
      visibleDevices(snapshot.devices ?? []).map(
        (device): ActivityLine => ({
          id: device.id,
          text: activityText(device, snapshot.apiKey.name, now),
          at: device.last_seen,
          detail: device.last_status === "error" ? explainFailure(device.last_message, deviceName(device)).summary : "",
          failed: device.last_status === "error",
        }),
      ),
    )
    .filter((line) => Number.isFinite(timeOf(line.at)))
    .toSorted((a, b) => timeOf(b.at) - timeOf(a.at))
    .slice(0, ACTIVITY_LIMIT);
