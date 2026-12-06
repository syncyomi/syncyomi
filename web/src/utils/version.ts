const RELEASE_VERSION = /^\d/;

export const displayVersion = (version: string): string =>
  RELEASE_VERSION.test(version) ? `v${version}` : version;
