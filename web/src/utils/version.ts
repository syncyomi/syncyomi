const RELEASE_VERSION = /^\d/;
const DEVELOPMENT_VERSIONS: ReadonlySet<string> = new Set(["dev", "develop", "master", "latest", ""]);
const RELEASE_HOST = "github.com";

export const displayVersion = (version: string): string =>
  RELEASE_VERSION.test(version) ? `v${version}` : version;

export const isDevelopmentVersion = (version: string): boolean => DEVELOPMENT_VERSIONS.has(version);

const parseUrl = (value: string): URL | null => {
  try {
    return new URL(value);
  } catch {
    return null;
  }
};

export const releasePageUrl = (url: string): string | null => {
  const parsed = parseUrl(url);
  return parsed?.protocol === "https:" && parsed.hostname === RELEASE_HOST ? parsed.href : null;
};

const VERSION_PREFIX = /^v/i;

export const normalizeVersion = (version: string): string =>
  version.trim().replace(VERSION_PREFIX, "");

export const sameVersion = (left: string, right: string): boolean =>
  normalizeVersion(left) === normalizeVersion(right);
