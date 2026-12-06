import type { StoredVersion } from "./changelogModel";

const SEEN_VERSION_KEY = "whatsNewSeenVersion";

export const readSeenVersion = (): StoredVersion => {
  try {
    const version = localStorage.getItem(SEEN_VERSION_KEY);
    return version ? { kind: "stored", version } : { kind: "absent" };
  } catch {
    return { kind: "blocked" };
  }
};

export const rememberSeenVersion = (version: string): void => {
  try {
    localStorage.setItem(SEEN_VERSION_KEY, version);
  } catch {
    return;
  }
};
