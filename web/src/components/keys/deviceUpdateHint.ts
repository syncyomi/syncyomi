const VERSION = /^v?(\d+(?:\.\d+)*)(?:[-+].*)?$/i;

const OLDER_METHOD_HINT = "Uses the older, slower sync. Update the app.";

const versionParts = (version: string): number[] | null => {
  const numbers = VERSION.exec(version.trim())?.[1];
  return numbers ? numbers.split(".").map(Number) : null;
};

export const compareAppVersions = (a: string, b: string): number | null => {
  const left = versionParts(a);
  const right = versionParts(b);
  if (!left || !right) return null;
  for (let index = 0; index < Math.max(left.length, right.length); index++) {
    const difference = (left[index] ?? 0) - (right[index] ?? 0);
    if (difference !== 0) return Math.sign(difference);
  }
  return 0;
};

const isNewer = (candidate: SyncDevice, than: SyncDevice): boolean =>
  (compareAppVersions(candidate.app_version, than.app_version) ?? 0) > 0;

const newestSameApp = (device: SyncDevice, devices: readonly SyncDevice[]): SyncDevice | null => {
  const app = device.app_name.trim().toLowerCase();
  if (!app) return null;
  let newest: SyncDevice | null = null;
  for (const other of devices) {
    if (other.id === device.id || other.app_name.trim().toLowerCase() !== app) continue;
    if (isNewer(other, newest ?? device)) newest = other;
  }
  return newest;
};

export const updateHint = (device: SyncDevice, devices: readonly SyncDevice[]): string | null => {
  if (!device.protocol) return null;
  if (device.protocol === "v1") return OLDER_METHOD_HINT;
  const newest = newestSameApp(device, devices);
  return newest
    ? `${newest.app_name} ${newest.app_version} is on another device. This one has ${device.app_version}.`
    : null;
};
