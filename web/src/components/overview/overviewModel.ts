import { explainFailure } from "@/components/keys/syncFailure";
import { countOf, formatCount } from "@/utils/count";
import {
  LEGACY_DEVICE_ID,
  STALE_SYNC_MS,
  backupSchedule,
  deviceLagCounts,
  deviceName,
  formatBytes,
  keyHealth,
  lagSummary,
  namedList,
  shownDeviceName,
  visibleDevices,
  type BackupSchedule,
  type KeyHealth,
  type SummaryParts,
} from "@/components/keys/syncKeyModel";

export interface KeySnapshot {
  readonly apiKey: APIKey;
  readonly status: SyncStatus | null | undefined;
  readonly statusPending: boolean;
  readonly devices: readonly SyncDevice[] | undefined;
  readonly devicesPending: boolean;
  readonly devicesFailed: boolean;
  readonly fetchedAt: number;
}

export interface OverviewTileModel {
  readonly label: string;
  readonly loading: boolean;
  readonly time: string | null;
  readonly value: string;
  readonly detail: string;
}

export type OverviewStage =
  | { readonly kind: "loading" }
  | { readonly kind: "create-key" }
  | { readonly kind: "connect-device"; readonly apiKey: APIKey }
  | { readonly kind: "overview" };

export interface AttentionItem {
  readonly kind: "failed" | "unavailable" | "older-method";
  readonly apiKey: APIKey;
  readonly sentence: SummaryParts;
}

interface LatestSync {
  readonly at: string;
  readonly device: string;
  readonly keyName: string;
}

interface DeviceTotals {
  readonly count: number;
  readonly summary: string;
}

interface LibraryTotals {
  readonly manga: number;
  readonly keysInUse: number;
}

interface BackupTotals {
  readonly bytes: number;
  readonly keys: number;
  readonly next: string;
}

interface ActivityLine {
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

export const attentionTitle = (count: number): string =>
  `${countOf(count, "key", "keys")} ${count === 1 ? "needs" : "need"} attention`;

const OLDER_METHOD_RECENT_MS = 30 * 24 * 60 * 60_000;

export const attentionKeyCount = (items: readonly AttentionItem[]): number =>
  new Set(items.map((item) => item.apiKey.key)).size;

const statusAttention = (snapshot: KeySnapshot, now: number): AttentionItem[] => {
  if (snapshot.statusPending) return [];
  const { apiKey } = snapshot;
  const health = keyHealth(snapshot.status, now);
  if (health === "unavailable") {
    const before = `Could not load the status of "${apiKey.name}". Retrying.`;
    return [{ kind: "unavailable", apiKey, sentence: { before, time: null, after: "" } }];
  }
  if (health !== "failed" || !snapshot.status) return [];
  const { last_message, last_device, last_event_at } = snapshot.status;
  const summary = explainFailure(last_message, shownDeviceName(last_device, snapshot.devices ?? [])).summary;
  return [
    {
      kind: "failed",
      apiKey,
      sentence: last_event_at
        ? { before: `"${apiKey.name}" failed to sync `, time: last_event_at, after: `: ${summary}.` }
        : { before: `"${apiKey.name}" failed to sync: ${summary}.`, time: null, after: "" },
    },
  ];
};

const olderMethodAttention = ({ apiKey, devices }: KeySnapshot, now: number): AttentionItem[] => {
  const recent = visibleDevices(devices ?? []).filter(
    (device) => device.protocol === "v1" && now - timeOf(device.last_seen) <= OLDER_METHOD_RECENT_MS,
  );
  if (recent.length === 0) return [];
  const names = recent.filter((device) => device.device_id !== LEGACY_DEVICE_ID).map(deviceName);
  const who = names.length > 0 ? namedList(names) : "A device";
  const verb = names.length > 1 ? "use" : "uses";
  const before = `${who} on "${apiKey.name}" ${verb} the older sync method, which stops working in SyncYomi 2.0.`;
  return [{ kind: "older-method", apiKey, sentence: { before, time: null, after: "" } }];
};

export const attentionItems = (snapshots: readonly KeySnapshot[], now: number): AttentionItem[] =>
  snapshots.flatMap((snapshot) => [...statusAttention(snapshot, now), ...olderMethodAttention(snapshot, now)]);

const lastUploader = (status: SyncStatus, devices: readonly SyncDevice[]): string =>
  status.last_status === "success" || status.last_status === "" ? shownDeviceName(status.last_device, devices) : "";

export const latestSync = (snapshots: readonly KeySnapshot[]): LatestSync | null => {
  let latest: LatestSync | null = null;
  for (const { snapshot, status } of loadedStatuses(snapshots)) {
    const at = status.last_synced_at;
    if (!at || !Number.isFinite(timeOf(at))) continue;
    if (latest === null || timeOf(at) > timeOf(latest.at)) {
      latest = { at, device: lastUploader(status, snapshot.devices ?? []), keyName: snapshot.apiKey.name };
    }
  }
  return latest;
};

export const deviceTotals = (snapshots: readonly KeySnapshot[]): DeviceTotals => {
  let count = 0;
  let upToDate = 0;
  let behind = 0;
  for (const snapshot of snapshots) {
    if (!snapshot.devices) continue;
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
  if (schedule?.isUpdating) return "saving now";
  return schedule?.dueIn ? `next ${schedule.dueIn}` : "";
};

export const firstBackupNote = (snapshots: readonly KeySnapshot[], now: number): string => {
  const schedule = soonestSchedule(snapshots, now);
  if (schedule?.isUpdating) return "Saving the first one now.";
  return schedule?.dueIn ? `First one ${schedule.dueIn}.` : "Saved a few minutes after a sync.";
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
  if (health === "not-used" && devices.length === 0) return "No devices";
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
        ? `${name}'s sync to ${keyName} did not finish`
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

const withUncounted = (detail: string, uncounted: number): string =>
  [detail, uncounted ? `${countOf(uncounted, "key", "keys")} not counted` : ""].filter(Boolean).join(" · ");

const tile = (label: string, loading: boolean, uncounted: number, shown: Omit<OverviewTileModel, "label" | "loading">): OverviewTileModel =>
  loading
    ? { label, loading, time: null, value: "", detail: "" }
    : { label, loading, ...shown, detail: withUncounted(shown.detail, uncounted) };

export const summaryTiles = (snapshots: readonly KeySnapshot[], now: number): OverviewTileModel[] => {
  const statusesLoading = snapshots.some((snapshot) => snapshot.statusPending);
  const devicesLoading = snapshots.some((snapshot) => snapshot.devicesPending);
  const statusesMissing = snapshots.filter((snapshot) => !snapshot.statusPending && snapshot.status === undefined).length;
  const devicesMissing = snapshots.filter((snapshot) => snapshot.devicesFailed).length;
  const last = latestSync(snapshots);
  const devices = deviceTotals(snapshots);
  const library = libraryTotals(snapshots);
  const backups = backupTotals(snapshots, now);

  return [
    tile(
      "Last sync",
      statusesLoading,
      statusesMissing,
      last
        ? { time: last.at, value: "", detail: last.device ? `${last.device} on "${last.keyName}"` : `On "${last.keyName}"` }
        : statusesMissing
          ? { time: null, value: "Unknown", detail: "" }
          : { time: null, value: "Not yet", detail: "No library uploaded." },
    ),
    tile("Devices", devicesLoading || statusesLoading, devicesMissing, {
      time: null,
      value: formatCount(devices.count),
      detail: devices.summary,
    }),
    tile(
      "Libraries",
      statusesLoading,
      statusesMissing,
      library
        ? { time: null, value: countOf(library.manga, "manga", "manga"), detail: `across ${countOf(library.keysInUse, "key", "keys")} in use` }
        : { time: null, value: "Not counted yet", detail: "Needs a sync from the latest app." },
    ),
    tile(
      "Server backups",
      statusesLoading,
      statusesMissing,
      backups
        ? {
            time: null,
            value: formatBytes(backups.bytes),
            detail: [`across ${countOf(backups.keys, "key", "keys")}`, backups.next].filter(Boolean).join(" · "),
          }
        : { time: null, value: "None yet", detail: firstBackupNote(snapshots, now) },
    ),
  ];
};

export const activityNote = (snapshots: readonly KeySnapshot[], lineCount: number): string => {
  const failed = snapshots.filter((snapshot) => snapshot.devicesFailed).length;
  if (failed) {
    return lineCount ? `Could not load device activity for ${countOf(failed, "key", "keys")}.` : "Could not load device activity.";
  }
  return lineCount ? "" : "No activity yet.";
};

export const SETUP_STEPS = 3;

const STEPS_LEFT = ["No steps", "One step", "Two steps"] as const;

export type FirstRunStage = Extract<OverviewStage, { kind: "create-key" | "connect-device" }>;

export const setupProgress = (stage: FirstRunStage): { done: number; text: string; description: string } => {
  const done = stage.kind === "create-key" ? 1 : 2;
  const left = STEPS_LEFT[SETUP_STEPS - done] ?? `${SETUP_STEPS - done} steps`;
  return {
    done,
    text: `${done} of ${SETUP_STEPS} done`,
    description: `${left} left to sync your library.`,
  };
};
