import { explainFailure, type FailureExplanation } from "./syncFailure";
import { deviceName, shownDeviceName } from "./syncKeyModel";

interface ConnectBaseline {
  readonly deviceIds: ReadonlySet<number> | null;
  readonly hadStatus: boolean | null;
  readonly openedAt?: number;
}

type ConnectAddress =
  | { readonly kind: "reachable"; readonly address: string }
  | { readonly kind: "network"; readonly addresses: readonly [string, ...string[]] }
  | { readonly kind: "this-computer" };

const LOOPBACK_HOSTS = [/^localhost$/, /\.localhost$/, /^127\.\d+\.\d+\.\d+$/, /^0\.0\.0\.0$/, /^::1?$/, /^::ffff:7f[0-9a-f]{2}:/, /^::ffff:127\./];

export type Connection =
  | { readonly kind: "waiting" }
  | { readonly kind: "connected"; readonly device: string | null; readonly mangaCount: number | null }
  | { readonly kind: "failed"; readonly device: string | null; readonly explanation: FailureExplanation };

const mangaCountOf = (status: SyncStatus | null | undefined): number | null =>
  status?.manga_count ? status.manga_count : null;

const isThisComputer = (hostname: string): boolean => {
  const host = hostname.toLowerCase().replace(/^\[|\]$/g, "").replace(/\.$/, "");
  return LOOPBACK_HOSTS.some((pattern) => pattern.test(host));
};

export const connectAddress = (
  origin: string,
  basePath: string,
  networkAddresses: readonly string[],
): ConnectAddress => {
  const url = new URL(basePath, origin);
  const path = url.pathname.replace(/\/$/, "");
  if (!isThisComputer(url.hostname)) return { kind: "reachable", address: `${url.origin}${path}` };
  const port = url.port ? `:${url.port}` : "";
  const [first, ...others] = networkAddresses.map((ip) => `${url.protocol}//${ip}${port}${path}`);
  return first === undefined ? { kind: "this-computer" } : { kind: "network", addresses: [first, ...others] };
};

const newestNewDevice = (baseline: ConnectBaseline, devices: readonly SyncDevice[]): SyncDevice | undefined => {
  const { deviceIds, openedAt } = baseline;
  const createdSinceOpening = (device: SyncDevice): boolean =>
    openedAt !== undefined && Date.parse(device.created_at) > openedAt;
  return devices
    .filter((device) => (deviceIds !== null && !deviceIds.has(device.id)) || createdSinceOpening(device))
    .toSorted((a, b) => Date.parse(b.last_seen) - Date.parse(a.last_seen))[0];
};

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
  if (baseline.hadStatus !== false || !status) return { kind: "waiting" };
  const name = shownDeviceName(status.last_device, devices) || null;
  if (status.last_status === "error") {
    return { kind: "failed", device: name, explanation: explainFailure(status.last_message, name ?? "") };
  }
  if (status.last_synced_at || status.last_status === "success") {
    return { kind: "connected", device: name, mangaCount: mangaCountOf(status) };
  }
  return { kind: "waiting" };
};
