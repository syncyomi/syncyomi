import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia } from "pinia";
import type { Changelog, ChangelogEntry, ChangelogRelease } from "@/types/Changelog";
import { bodyText, findButton, mountWithProviders } from "@/test/mountWithProviders";
import { createTestRouter } from "@/test/testRouter";

const { api } = vi.hoisted(() => ({
  api: { changelog: vi.fn(), getConfig: vi.fn(), latest: vi.fn() },
}));

vi.mock("@/api/APIClient", () => ({
  APIClient: {
    changelog: { get: api.changelog },
    config: { get: api.getConfig },
    updates: { getLatestRelease: api.latest },
  },
}));

import WhatsNewView from "./WhatsNewView.vue";

const RELEASE_PAGE = "https://github.com/SyncYomi/SyncYomi/releases/tag/v1.9.0";

const entry = (extra: Partial<ChangelogEntry> = {}): ChangelogEntry => ({
  type: "feature",
  text: "Sign in with a passkey.",
  author: "kaiserbh",
  pr: 348,
  first_contribution: false,
  ...extra,
});

const release = (version: string, date: string, entries: ChangelogEntry[]): ChangelogRelease => ({
  version,
  date,
  entries,
});

const HISTORY: Changelog = {
  current_version: "v1.8.1",
  releases: [
    release("1.8.1", "2026-12-03", [entry({ type: "fix", text: "Passkeys start switched off.", pr: 376 })]),
    release("1.8.0", "2026-12-02", [
      entry({ text: "Set `webauthnOrigin` to use <b>passkeys</b>." }),
      entry({ type: "docs", text: "A guide.", author: "new-contributor", pr: 381, first_contribution: true }),
      entry({ type: "fix", text: "Nobody to credit.", author: "", pr: 0 }),
      entry({ type: "internal", text: "Plumbing one.", pr: 365 }),
      entry({ type: "internal", text: "Plumbing two.", pr: 367 }),
    ]),
  ],
};

const manyReleases = (count: number): Changelog => ({
  current_version: "1.0.0",
  releases: Array.from({ length: count }, (_, index) =>
    release(`1.${count - index}.0`, "2026-01-01", [entry({ text: `Change ${index}.` })]),
  ),
});

const mountPage = async () => {
  const router = await createTestRouter("/whats-new");
  const mounted = mountWithProviders(WhatsNewView, {}, new QueryClient(), createPinia(), [router]);
  await flushPromises();
  return mounted;
};

const headings = (level: string): string[] =>
  [...document.querySelectorAll(level)].map((heading) => heading.textContent?.trim() ?? "");

const releaseCard = (version: string): HTMLElement => {
  const heading = [...document.querySelectorAll("h2")].find((h) => h.textContent?.trim() === version);
  const card = heading?.closest("article");
  if (!card) throw new Error(`No card for ${version}`);
  return card;
};

const link = (name: string | RegExp, root: ParentNode = document.body): HTMLAnchorElement => {
  const found = [...root.querySelectorAll<HTMLAnchorElement>("a")].find((candidate) => {
    const label = (candidate.textContent ?? "").replace(/\s+/g, " ").trim();
    return typeof name === "string" ? label === name : name.test(label);
  });
  if (!found) throw new Error(`No link named ${String(name)}`);
  return found;
};

describe("WhatsNewView", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(api).forEach((mock) => mock.mockReset());
    api.changelog.mockResolvedValue(HISTORY);
    api.getConfig.mockResolvedValue({ version: "1.8.1" });
    api.latest.mockResolvedValue(new Response(null, { status: 204 }));
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("titles the page and describes it", async () => {
    await mountPage();

    expect(headings("h1")).toEqual(["What's new"]);
    expect(bodyText()).toContain("Every change to SyncYomi, and who made it.");
  });

  it("shows one card per release with its date and marks the installed one", async () => {
    await mountPage();

    expect(headings("h2")).toEqual(["v1.8.1", "v1.8.0"]);
    expect(releaseCard("v1.8.1").textContent).toContain("Installed");
    expect(releaseCard("v1.8.1").querySelector("time")?.getAttribute("datetime")).toBe("2026-12-03");
    expect(releaseCard("v1.8.1").textContent).toContain("3 December 2026");
    expect(releaseCard("v1.8.0").textContent).not.toContain("Installed");
    expect(releaseCard("v1.8.0").hasAttribute("aria-labelledby")).toBe(false);
  });

  it("groups the entries a person reads under headings, as lists", async () => {
    await mountPage();

    const card = releaseCard("v1.8.0");
    expect([...card.querySelectorAll("h3")].map((h) => h.textContent?.trim())).toEqual([
      "New",
      "Fixed",
      "Documentation",
    ]);
    expect(card.querySelectorAll("h3 + ul > li")).toHaveLength(3);
  });

  it("credits the author and the pull request with links that open in a new tab", async () => {
    await mountPage();

    const card = releaseCard("v1.8.0");
    const author = link(/^@new-contributor/, card);
    expect(author.getAttribute("href")).toBe("https://github.com/new-contributor");
    expect(author.getAttribute("target")).toBe("_blank");
    expect(author.getAttribute("rel")).toBe("noopener noreferrer");
    expect(author.textContent).toContain("(opens in a new tab)");
    const pr = link(/#381/, card);
    expect(pr.getAttribute("href")).toBe("https://github.com/SyncYomi/SyncYomi/pull/381");
    expect(pr.getAttribute("rel")).toBe("noopener noreferrer");
    expect(card.textContent).toContain("First contribution");
    const avatar = card.querySelector("img[src=\"https://github.com/new-contributor.png?size=64\"]");
    expect(avatar).not.toBeNull();
    expect(avatar?.getAttribute("alt")).toBe("");
    expect(avatar?.getAttribute("referrerpolicy")).toBe("no-referrer");
  });

  it("leaves out the credit parts an entry does not have", async () => {
    await mountPage();

    const item = [...releaseCard("v1.8.0").querySelectorAll("li")].find((li) =>
      li.textContent?.includes("Nobody to credit."),
    );
    expect(item?.querySelectorAll("a")).toHaveLength(0);
    expect(item?.textContent).not.toContain("#0");
  });

  it.each([1.5, -3, Number.MAX_SAFE_INTEGER + 2])("does not link pull request %s", async (pr) => {
    api.changelog.mockResolvedValue({
      current_version: "1.8.1",
      releases: [release("1.8.1", "2026-12-03", [entry({ author: "", pr })])],
    });

    await mountPage();

    expect(releaseCard("v1.8.1").querySelectorAll("a")).toHaveLength(0);
  });

  it("shows inline code as code and never as markup", async () => {
    await mountPage();

    const card = releaseCard("v1.8.0");
    expect([...card.querySelectorAll("code")].map((code) => code.textContent)).toEqual(["webauthnOrigin"]);
    expect(card.querySelector("b")).toBeNull();
    expect(card.textContent).toContain("to use <b>passkeys</b>.");
  });

  it("keeps technical changes behind a disclosure", async () => {
    await mountPage();

    const card = releaseCard("v1.8.0");
    const toggle = findButton("Show 2 technical changes", card);
    const region = document.getElementById(toggle.getAttribute("aria-controls") ?? "");
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(region?.hidden).toBe(true);
    expect(card.textContent).not.toContain("Plumbing one.");

    toggle.click();
    await flushPromises();

    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    expect(toggle.textContent?.trim()).toBe("Hide technical changes");
    expect(region?.hidden).toBe(false);
    expect(region?.textContent).toContain("Plumbing one.");
    expect(region?.textContent).toContain("Plumbing two.");
  });

  it("has no technical disclosure on a release without technical changes", async () => {
    await mountPage();

    expect(() => findButton(/technical/, releaseCard("v1.8.1"))).toThrow();
  });

  it("shows the newest five releases and reveals the rest on request", async () => {
    api.changelog.mockResolvedValue(manyReleases(7));
    await mountPage();
    expect(headings("h2")).toHaveLength(5);

    findButton("Show older releases").click();
    await flushPromises();

    expect(headings("h2")).toHaveLength(7);
    expect(document.activeElement?.textContent?.trim()).toBe("v1.2.0");
    expect(() => findButton("Show older releases")).toThrow();
  });

  it("reveals a long history ten releases at a time", async () => {
    api.changelog.mockResolvedValue(manyReleases(30));
    await mountPage();
    expect(headings("h2")).toHaveLength(5);

    findButton("Show older releases").click();
    await flushPromises();

    expect(headings("h2")).toHaveLength(15);
    expect(document.activeElement?.textContent?.trim()).toBe("v1.25.0");

    findButton("Show older releases").click();
    await flushPromises();

    expect(headings("h2")).toHaveLength(25);
    expect(document.activeElement?.textContent?.trim()).toBe("v1.15.0");

    findButton("Show older releases").click();
    await flushPromises();

    expect(headings("h2")).toHaveLength(30);
    expect(document.activeElement?.textContent?.trim()).toBe("v1.5.0");
    expect(() => findButton("Show older releases")).toThrow();
  });

  it("offers no older releases when there are five or fewer", async () => {
    api.changelog.mockResolvedValue(manyReleases(5));

    await mountPage();

    expect(() => findButton("Show older releases")).toThrow();
  });

  it("shows placeholders while the history loads", async () => {
    api.changelog.mockReturnValue(new Promise(() => {}));

    await mountPage();

    const status = document.querySelector("[role='status']");
    expect(status?.textContent).toContain("Loading the release history");
    expect(status?.closest("[aria-busy='true']")).toBeNull();
  });

  it("offers a retry when the history cannot be loaded", async () => {
    api.changelog.mockRejectedValueOnce(new Error("offline"));
    await mountPage();
    expect(document.querySelector("[role='alert']")?.textContent).toContain(
      "Could not load releases.",
    );

    findButton("Try again").click();
    await flushPromises();

    expect(headings("h2")).toEqual(["v1.8.1", "v1.8.0"]);
  });

  it("says so when there are no releases", async () => {
    api.changelog.mockResolvedValue({ current_version: "1.0.0", releases: [] });

    await mountPage();

    expect(bodyText()).toContain("No releases yet.");
  });

  it("marks nothing installed on a development build and says why", async () => {
    api.changelog.mockResolvedValue({ ...HISTORY, current_version: "dev" });

    await mountPage();

    expect(bodyText()).not.toContain("Installed");
    expect(bodyText()).toContain("Development build, so no release is marked as installed.");
  });

  describe("update available", () => {
    beforeEach(() => {
      api.latest.mockResolvedValue({
        tag_name: "v1.9.0",
        name: "v1.9.0",
        html_url: RELEASE_PAGE,
        published_at: "2026-12-06T10:00:00Z",
        body: "## Remote <script>notes</script>",
      });
    });

    it("leads with the new version and how to update", async () => {
      await mountPage();

      expect(headings("h2")[0]).toBe("v1.9.0 is available");
      expect(document.querySelector("section[aria-labelledby]")?.textContent).toContain("Newer version");
      expect(bodyText()).toContain("Released 6 December 2026 · you have v1.8.1");
      expect(headings("h3")).toContain("How to update");
      expect(document.querySelector("code")?.textContent).toBe(
        "docker compose pull && docker compose up -d",
      );
      expect(findButton(/^Copy/)).toBeTruthy();
      expect(bodyText()).toContain("With Docker, run this next to your compose file. Your data is kept.");
      expect(bodyText()).toContain(
        "If your compose file pins a version, change it first.",
      );
      expect(bodyText()).toContain("Not on Docker? Download v1.9.0 from the release page");
    });

    it("links to the release notes and the download on GitHub", async () => {
      await mountPage();

      expect(link(/^View release notes/).getAttribute("href")).toBe(RELEASE_PAGE);
      expect(link(/^Download v1.9.0 from the release page/).getAttribute("href")).toBe(RELEASE_PAGE);
      expect(link(/^View release notes/).getAttribute("rel")).toBe("noopener noreferrer");
    });

    it("never shows the release body from GitHub", async () => {
      await mountPage();

      expect(bodyText()).not.toContain("Remote");
    });

    it("drops the links when the release page is not on GitHub", async () => {
      api.latest.mockResolvedValue({ tag_name: "v1.9.0", html_url: "https://evil.example/r" });

      await mountPage();

      expect(headings("h2")[0]).toBe("v1.9.0 is available");
      expect(() => link(/^View release notes/)).toThrow();
      expect(() => link(/^Download v1.9.0/)).toThrow();
      expect(bodyText()).toContain("Not on Docker? Download v1.9.0 from the release page and replace the old file.");
    });
  });

  it("does not ask about updates on a development build", async () => {
    api.getConfig.mockResolvedValue({ version: "dev" });
    api.latest.mockResolvedValue({ tag_name: "v1.9.0", html_url: RELEASE_PAGE });

    await mountPage();

    expect(api.latest).not.toHaveBeenCalled();
    expect(bodyText()).not.toContain("is available");
  });

  it("has no update card when the server is up to date", async () => {
    await mountPage();

    expect(bodyText()).not.toContain("is available");
  });
});
