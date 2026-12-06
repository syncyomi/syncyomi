import { explainFailure, type FailureExplanation } from "./syncFailure";
import { deviceName } from "./syncKeyModel";

export interface ConnectBaseline {
  readonly deviceIds: ReadonlySet<number>;
  readonly hadStatus: boolean;
}

export type Connection =
  | { readonly kind: "waiting" }
  | { readonly kind: "connected"; readonly device: string | null; readonly mangaCount: number | null }
  | { readonly kind: "failed"; readonly device: string | null; readonly explanation: FailureExplanation };

export const connectBaseline = (
  devices: readonly SyncDevice[],
  status: SyncStatus | null | undefined,
): ConnectBaseline => ({
  deviceIds: new Set(devices.map((device) => device.id)),
  hadStatus: Boolean(status),
});

const mangaCountOf = (status: SyncStatus | null | undefined): number | null =>
  status?.manga_count ? status.manga_count : null;

const newestNewDevice = (baseline: ConnectBaseline, devices: readonly SyncDevice[]): SyncDevice | undefined =>
  devices
    .filter((device) => !baseline.deviceIds.has(device.id))
    .toSorted((a, b) => Date.parse(b.last_seen) - Date.parse(a.last_seen))[0];

export const detectConnection = (
  baseline: ConnectBaseline,
  devices: readonly SyncDevice[],
  status: SyncStatus | null | undefined,
): Connection => {
  const device = newestNewDevice(baseline, devices);
  if (device) {
    const name = deviceName(device);
    return device.last_status === "error"
      ? { kind: "failed", device: name, explanation: explainFailure(device.last_message, name) }
      : { kind: "connected", device: name, mangaCount: mangaCountOf(status) };
  }
  if (baseline.hadStatus || !status) return { kind: "waiting" };
  const name = status.last_device || null;
  if (status.last_status === "error") {
    return { kind: "failed", device: name, explanation: explainFailure(status.last_message, status.last_device) };
  }
  if (status.last_synced_at || status.last_status === "success") {
    return { kind: "connected", device: name, mangaCount: mangaCountOf(status) };
  }
  return { kind: "waiting" };
};
