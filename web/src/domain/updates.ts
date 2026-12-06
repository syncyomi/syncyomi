import type { GithubRelease } from "@/types/Update";
import { isDevelopmentVersion } from "@/utils/version";

export const checksForUpdates = (serverVersion: string | undefined): boolean =>
  serverVersion !== undefined && !isDevelopmentVersion(serverVersion);

const isRelease = (value: unknown): value is GithubRelease =>
  typeof value === "object" &&
  value !== null &&
  "tag_name" in value &&
  typeof value.tag_name === "string" &&
  value.tag_name !== "";

export const availableRelease = (
  data: unknown,
  serverVersion: string | undefined,
): GithubRelease | null => (checksForUpdates(serverVersion) && isRelease(data) ? data : null);
