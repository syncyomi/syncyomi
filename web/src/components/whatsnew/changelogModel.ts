import { format, isValid, parse } from "date-fns";
import type { Changelog, ChangelogEntry, ChangelogRelease, ChangeType } from "@/types/Changelog";
import { isDevelopmentVersion, sameVersion } from "@/utils/version";
import { countOf } from "@/components/keys/syncKeyModel";

export type VisibleChangeType = Exclude<ChangeType, "internal">;

export interface EntryGroup {
  readonly type: VisibleChangeType;
  readonly label: string;
  readonly entries: readonly ChangelogEntry[];
}

export interface TextSegment {
  readonly kind: "text" | "code";
  readonly value: string;
}

export interface ThanksPart {
  readonly kind: "text" | "name";
  readonly value: string;
}

export type StoredVersion =
  | { readonly kind: "blocked" }
  | { readonly kind: "absent" }
  | { readonly kind: "stored"; readonly version: string };

export type SeenVersionDecision =
  | { readonly kind: "nothing" }
  | { readonly kind: "remember" }
  | { readonly kind: "show"; readonly release: ChangelogRelease; readonly previousVersion: string };

export const RELEASES_SHOWN_FIRST = 5;

export const GROUP_LABELS = {
  feature: "New",
  fix: "Fixed",
  docs: "Documentation",
} as const satisfies Record<VisibleChangeType, string>;

const GROUP_ORDER: readonly VisibleChangeType[] = ["feature", "fix", "docs"];
const RELEASE_DATE = /^\d{4}-\d{2}-\d{2}$/;
const DATE_FORMAT = "d MMMM yyyy";
const CODE_SPAN = /`([^`]+)`/g;
const NAME_LIST = new Intl.ListFormat("en-US", { style: "long", type: "conjunction" });
const PROFILE_BASE = "https://github.com/";
const PULL_REQUEST_BASE = "https://github.com/SyncYomi/SyncYomi/pull/";

export const entryGroups = (entries: readonly ChangelogEntry[]): EntryGroup[] =>
  GROUP_ORDER.map((type) => ({
    type,
    label: GROUP_LABELS[type],
    entries: entries.filter((entry) => entry.type === type),
  })).filter((group) => group.entries.length > 0);

export const visibleEntries = (entries: readonly ChangelogEntry[]): ChangelogEntry[] =>
  entryGroups(entries).flatMap((group) => [...group.entries]);

export const technicalEntries = (entries: readonly ChangelogEntry[]): ChangelogEntry[] =>
  entries.filter((entry) => entry.type === "internal");

export const isInstalledRelease = (release: ChangelogRelease, currentVersion: string): boolean =>
  !isDevelopmentVersion(currentVersion) && sameVersion(release.version, currentVersion);

export const textSegments = (text: string): TextSegment[] => {
  const segments: TextSegment[] = [];
  let plainStart = 0;
  for (const match of text.matchAll(CODE_SPAN)) {
    if (match.index > plainStart) {
      segments.push({ kind: "text", value: text.slice(plainStart, match.index) });
    }
    segments.push({ kind: "code", value: match[1] ?? "" });
    plainStart = match.index + match[0].length;
  }
  if (plainStart < text.length) segments.push({ kind: "text", value: text.slice(plainStart) });
  return segments;
};

const creditedLogins = (entries: readonly ChangelogEntry[]): string[] => {
  const seen = new Set<string>();
  const logins: string[] = [];
  for (const { author } of entries) {
    const key = author.toLowerCase();
    if (!author || seen.has(key)) continue;
    seen.add(key);
    logins.push(author);
  }
  return logins;
};

export const thanksParts = (entries: readonly ChangelogEntry[]): ThanksPart[] | null => {
  const logins = creditedLogins(entries);
  if (logins.length === 0) return null;
  const names = NAME_LIST.formatToParts(logins.map((login) => `@${login}`)).map(
    (part): ThanksPart => ({ kind: part.type === "element" ? "name" : "text", value: part.value }),
  );
  return [{ kind: "text", value: "Thanks to " }, ...names, { kind: "text", value: " for this release." }];
};

export const seenVersionDecision = (
  stored: StoredVersion,
  changelog: Changelog,
): SeenVersionDecision => {
  const current = changelog.current_version;
  if (stored.kind === "blocked" || isDevelopmentVersion(current)) return { kind: "nothing" };
  if (stored.kind === "absent") return { kind: "remember" };
  if (sameVersion(stored.version, current)) return { kind: "nothing" };
  const release = changelog.releases.find((candidate) => sameVersion(candidate.version, current));
  if (!release || visibleEntries(release.entries).length === 0) return { kind: "remember" };
  return { kind: "show", release, previousVersion: stored.version };
};

export const formatReleaseDate = (date: string): string => {
  if (!RELEASE_DATE.test(date)) return date;
  const parsed = parse(date, "yyyy-MM-dd", new Date());
  return isValid(parsed) ? format(parsed, DATE_FORMAT) : date;
};

export const formatPublishedDate = (value: unknown): string | null => {
  if (typeof value !== "string" && !(value instanceof Date)) return null;
  const date = new Date(value);
  return isValid(date) ? format(date, DATE_FORMAT) : null;
};

export const technicalToggleLabel = (count: number, expanded: boolean): string =>
  expanded ? "Hide technical changes" : `Show ${countOf(count, "technical change", "technical changes")}`;

export const contributorUrl = (login: string): string => `${PROFILE_BASE}${encodeURIComponent(login)}`;

export const pullRequestUrl = (pr: number): string => `${PULL_REQUEST_BASE}${pr}`;

export const initialOf = (login: string): string => login.charAt(0).toLocaleUpperCase("en-US");
