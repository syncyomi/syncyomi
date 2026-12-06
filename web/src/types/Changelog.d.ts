export type ChangeType = "feature" | "fix" | "docs" | "internal";

export interface ChangelogEntry {
  type: ChangeType;
  text: string;
  author: string;
  pr: number;
  first_contribution: boolean;
}

export interface ChangelogRelease {
  version: string;
  date: string;
  entries: ChangelogEntry[];
}

export interface Changelog {
  current_version: string;
  releases: ChangelogRelease[];
}
