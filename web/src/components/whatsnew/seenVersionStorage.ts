import type { StoredVersion } from "./changelogModel";

const SEEN_VERSION_KEY = "whatsNewSeenVersion";

/** Browsers throw from localStorage when site data is blocked, so the after-update dialog then never shows. */
export const readSeenVersion = (): StoredVersion => {
  try {
    const version = localStorage.getItem(SEEN_VERSION_KEY);
    return version ? { kind: "stored", version } : { kind: "absent" };
  } catch {
    return { kind: "blocked" };
  }
};

/** Browsers throw from localStorage when site data is blocked, so the version is then not remembered. */
export const rememberSeenVersion = (version: string): boolean => {
  try {
    localStorage.setItem(SEEN_VERSION_KEY, version);
    return true;
  } catch {
    return false;
  }
};
