import { describe, expect, it } from "vitest";
import type { Changelog, ChangelogEntry, ChangelogRelease } from "@/types/Changelog";
import {
  avatarUrl,
  contributorUrl,
  entryGroups,
  formatPublishedDate,
  formatReleaseDate,
  hasPullRequest,
  initialOf,
  isInstalledRelease,
  pullRequestUrl,
  seenVersionDecision,
  technicalEntries,
  technicalToggleLabel,
  textSegments,
  thanksParts,
  visibleEntries,
} from "./changelogModel";

const entry = (extra: Partial<ChangelogEntry> = {}): ChangelogEntry => ({
  type: "feature",
  text: "Sign in with a passkey.",
  author: "kaiserbh",
  pr: 348,
  first_contribution: false,
  ...extra,
});

const release = (version: string, entries: ChangelogEntry[] = [entry()]): ChangelogRelease => ({
  version,
  date: "2026-12-03",
  entries,
});

const changelog = (currentVersion: string, releases: ChangelogRelease[]): Changelog => ({
  current_version: currentVersion,
  releases,
});

const thanksText = (entries: ChangelogEntry[]): string | undefined =>
  thanksParts(entries)
    ?.map((part) => part.value)
    .join("");

describe("entryGroups", () => {
  it("groups entries under New, Fixed and Documentation in that order", () => {
    const entries = [
      entry({ type: "docs", text: "A guide." }),
      entry({ type: "fix", text: "A fix." }),
      entry({ type: "feature", text: "A feature." }),
      entry({ type: "fix", text: "Another fix." }),
    ];

    const groups = entryGroups(entries);

    expect(groups.map((group) => group.label)).toEqual(["New", "Fixed", "Documentation"]);
    expect(groups[1]?.entries.map((item) => item.text)).toEqual(["A fix.", "Another fix."]);
  });

  it("leaves out empty groups and technical entries", () => {
    const groups = entryGroups([entry({ type: "fix" }), entry({ type: "internal" })]);

    expect(groups.map((group) => group.label)).toEqual(["Fixed"]);
  });

  it("returns no groups when there is nothing to show", () => {
    expect(entryGroups([entry({ type: "internal" })])).toEqual([]);
  });
});

describe("visible and technical entries", () => {
  it("splits technical entries from the ones people read", () => {
    const entries = [entry({ type: "internal", text: "Plumbing." }), entry({ text: "A feature." })];

    expect(technicalEntries(entries).map((item) => item.text)).toEqual(["Plumbing."]);
    expect(visibleEntries(entries).map((item) => item.text)).toEqual(["A feature."]);
  });
});

describe("isInstalledRelease", () => {
  it.each([
    ["1.8.1", "1.8.1"],
    ["1.8.1", "v1.8.1"],
    ["v1.8.1", "1.8.1"],
  ])("matches release %s against running version %s", (version, current) => {
    expect(isInstalledRelease(release(version), current)).toBe(true);
  });

  it("does not match another version", () => {
    expect(isInstalledRelease(release("1.8.0"), "1.8.1")).toBe(false);
  });

  it("never marks a release installed on a development build", () => {
    expect(isInstalledRelease(release("dev"), "dev")).toBe(false);
  });
});

describe("textSegments", () => {
  it("keeps plain text as one segment", () => {
    expect(textSegments("A plain fix.")).toEqual([{ kind: "text", value: "A plain fix." }]);
  });

  it("turns single-backtick spans into code", () => {
    expect(textSegments("Set `webauthnOrigin` in `config.toml`.")).toEqual([
      { kind: "text", value: "Set " },
      { kind: "code", value: "webauthnOrigin" },
      { kind: "text", value: " in " },
      { kind: "code", value: "config.toml" },
      { kind: "text", value: "." },
    ]);
  });

  it("handles code at the start and end", () => {
    expect(textSegments("`a` b `c`")).toEqual([
      { kind: "code", value: "a" },
      { kind: "text", value: " b " },
      { kind: "code", value: "c" },
    ]);
  });

  it("keeps an unbalanced backtick literal", () => {
    expect(textSegments("Run `a` then `b")).toEqual([
      { kind: "text", value: "Run " },
      { kind: "code", value: "a" },
      { kind: "text", value: " then `b" },
    ]);
  });

  it("keeps empty backtick pairs literal", () => {
    expect(textSegments("Quotes `` stay.")).toEqual([{ kind: "text", value: "Quotes `` stay." }]);
  });

  it("does not interpret markup", () => {
    expect(textSegments("<b>bold</b>")).toEqual([{ kind: "text", value: "<b>bold</b>" }]);
  });
});

describe("thanksParts", () => {
  it("thanks one author", () => {
    expect(thanksText([entry()])).toBe("Thanks to @kaiserbh for this release.");
  });

  it("thanks two authors with and", () => {
    expect(thanksText([entry(), entry({ author: "new-contributor" })])).toBe(
      "Thanks to @kaiserbh and @new-contributor for this release.",
    );
  });

  it("lists three authors with commas", () => {
    expect(thanksText([entry({ author: "a" }), entry({ author: "b" }), entry({ author: "c" })])).toBe(
      "Thanks to @a, @b, and @c for this release.",
    );
  });

  it("names each author once, ignoring case", () => {
    expect(thanksText([entry(), entry({ author: "KaiserBH" }), entry()])).toBe(
      "Thanks to @kaiserbh for this release.",
    );
  });

  it("marks the names so they can stand out", () => {
    expect(thanksParts([entry()])).toEqual([
      { kind: "text", value: "Thanks to " },
      { kind: "name", value: "@kaiserbh" },
      { kind: "text", value: " for this release." },
    ]);
  });

  it("skips entries without an author", () => {
    expect(thanksText([entry({ author: "" }), entry({ author: "b" })])).toBe(
      "Thanks to @b for this release.",
    );
  });

  it("thanks people for several releases when more than one is shown", () => {
    expect(thanksParts([entry()], 2)?.map((part) => part.value).join("")).toBe(
      "Thanks to @kaiserbh for these releases.",
    );
  });

  it("returns null when nobody is credited", () => {
    expect(thanksParts([entry({ author: "" })])).toBeNull();
  });
});

describe("seenVersionDecision", () => {
  const history = [release("1.8.1", [entry({ type: "fix" })]), release("1.8.0")];
  const stored = (version: string) => ({ kind: "stored", version }) as const;

  it("does nothing on a development build", () => {
    expect(seenVersionDecision(stored("1.8.0"), changelog("dev", history))).toEqual({ kind: "nothing" });
  });

  it("does nothing when storage is blocked", () => {
    expect(seenVersionDecision({ kind: "blocked" }, changelog("1.8.1", history))).toEqual({
      kind: "nothing",
    });
  });

  it("remembers the version silently on the first visit", () => {
    expect(seenVersionDecision({ kind: "absent" }, changelog("1.8.1", history))).toEqual({
      kind: "remember",
    });
  });

  it("does nothing when the version was already seen", () => {
    expect(seenVersionDecision(stored("v1.8.1"), changelog("1.8.1", history))).toEqual({
      kind: "nothing",
    });
  });

  it("shows the release after an update", () => {
    expect(seenVersionDecision(stored("1.8.0"), changelog("1.8.1", history))).toEqual({
      kind: "show",
      currentVersion: "1.8.1",
      previousVersion: "1.8.0",
      releases: [history[0]],
      earlierCount: 0,
    });
  });

  it("remembers silently after a downgrade", () => {
    const withNewer = [release("1.9.0"), ...history];

    expect(seenVersionDecision(stored("1.9.0"), changelog("1.8.1", withNewer))).toEqual({
      kind: "remember",
    });
  });

  it("remembers silently when the history has no entry for the running version", () => {
    expect(seenVersionDecision(stored("1.8.0"), changelog("1.9.0", history))).toEqual({
      kind: "remember",
    });
  });

  it("remembers silently when the new releases have only technical changes", () => {
    const technicalOnly = [release("1.8.1", [entry({ type: "internal" })]), release("1.8.0")];

    expect(seenVersionDecision(stored("1.8.0"), changelog("1.8.1", technicalOnly))).toEqual({
      kind: "remember",
    });
  });

  it("shows every release that was skipped, newest first", () => {
    const skipped = [
      release("1.8.1", [entry({ type: "fix" })]),
      release("1.8.0", [entry({ type: "internal" })]),
      release("1.7.1", [entry({ type: "docs" })]),
      release("1.7.0"),
    ];

    const decision = seenVersionDecision(stored("1.7.0"), changelog("1.8.1", skipped));

    expect(decision.kind === "show" && decision.releases.map((item) => item.version)).toEqual([
      "1.8.1",
      "1.7.1",
    ]);
    expect(decision.kind === "show" && decision.earlierCount).toBe(0);
  });

  it("shows the five newest skipped releases and counts the rest", () => {
    const versions = ["1.8.1", "1.8.0", "1.7.4", "1.7.3", "1.7.2", "1.7.1", "1.7.0", "1.6.0"];
    const long = versions.map((version) => release(version));

    const decision = seenVersionDecision(stored("1.6.0"), changelog("1.8.1", long));

    expect(decision.kind === "show" && decision.releases.map((item) => item.version)).toEqual(
      versions.slice(0, 5),
    );
    expect(decision.kind === "show" && decision.earlierCount).toBe(2);
  });

  it("shows only the running release when the stored version is not in the history", () => {
    const decision = seenVersionDecision(stored("0.9.0"), changelog("1.8.1", history));

    expect(decision.kind === "show" && decision.releases.map((item) => item.version)).toEqual(["1.8.1"]);
  });

  it("shows a skipped release even when the running one has only technical changes", () => {
    const quietLatest = [release("1.8.1", [entry({ type: "internal" })]), release("1.8.0"), release("1.7.0")];

    const decision = seenVersionDecision(stored("1.7.0"), changelog("1.8.1", quietLatest));

    expect(decision.kind === "show" && decision.releases.map((item) => item.version)).toEqual(["1.8.0"]);
  });
});

describe("formatting", () => {
  it("formats a release date as a day, month and year", () => {
    expect(formatReleaseDate("2026-12-03")).toBe("3 December 2026");
  });

  it("keeps a date it cannot read as it is", () => {
    expect(formatReleaseDate("soon")).toBe("soon");
  });

  it("formats when a GitHub release was published, and skips a missing date", () => {
    expect(formatPublishedDate("2026-12-06T10:00:00Z")).toBe("6 December 2026");
    expect(formatPublishedDate("")).toBeNull();
  });

  it("labels the technical changes toggle with a count", () => {
    expect(technicalToggleLabel(3, false)).toBe("Show 3 technical changes");
    expect(technicalToggleLabel(1, false)).toBe("Show 1 technical change");
    expect(technicalToggleLabel(3, true)).toBe("Hide technical changes");
  });

  it("accepts only a positive whole pull request number", () => {
    expect(hasPullRequest(376)).toBe(true);
    expect(hasPullRequest(0)).toBe(false);
    expect(hasPullRequest(-3)).toBe(false);
    expect(hasPullRequest(1.5)).toBe(false);
    expect(hasPullRequest(Number.NaN)).toBe(false);
    expect(hasPullRequest(2 ** 60)).toBe(false);
  });

  it("treats the zero time Go sends for a missing date as missing", () => {
    expect(formatPublishedDate("0001-01-01T00:00:00Z")).toBeNull();
  });

  it("links contributors and pull requests on GitHub", () => {
    expect(contributorUrl("kaiserbh")).toBe("https://github.com/kaiserbh");
    expect(pullRequestUrl(376)).toBe("https://github.com/SyncYomi/SyncYomi/pull/376");
  });

  it("builds the avatar address of a GitHub login, and none for anything else", () => {
    expect(avatarUrl("kaiserbh")).toBe("https://github.com/kaiserbh.png?size=64");
    expect(avatarUrl("Lolle2000la")).toBe("https://github.com/Lolle2000la.png?size=64");
    expect(avatarUrl("some-user")).toBe("https://github.com/some-user.png?size=64");
    expect(avatarUrl("")).toBeUndefined();
    expect(avatarUrl("a/b")).toBeUndefined();
    expect(avatarUrl("../x")).toBeUndefined();
    expect(avatarUrl("name with space")).toBeUndefined();
  });

  it("uses the first letter of a login for its initial", () => {
    expect(initialOf("kaiserbh")).toBe("K");
  });
});
