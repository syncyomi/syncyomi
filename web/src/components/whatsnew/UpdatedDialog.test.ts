import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia } from "pinia";
import type { Changelog, ChangelogEntry } from "@/types/Changelog";
import { bodyText, dialog, findButton, isDialogOpen, mountWithProviders } from "@/test/mountWithProviders";
import { createTestRouter } from "@/test/testRouter";

const { api } = vi.hoisted(() => ({ api: { changelog: vi.fn() } }));

vi.mock("@/api/APIClient", () => ({ APIClient: { changelog: { get: api.changelog } } }));

import UpdatedDialog from "./UpdatedDialog.vue";

const SEEN_KEY = "whatsNewSeenVersion";

const entry = (extra: Partial<ChangelogEntry> = {}): ChangelogEntry => ({
  type: "feature",
  text: "Source categories now sync.",
  author: "kaiserbh",
  pr: 382,
  first_contribution: false,
  ...extra,
});

const history = (currentVersion: string, entries: ChangelogEntry[]): Changelog => ({
  current_version: currentVersion,
  releases: [
    { version: "1.9.0", date: "2026-12-06", entries },
    { version: "1.8.1", date: "2026-12-03", entries: [entry({ type: "fix" })] },
  ],
});

const UPDATE = history("1.9.0", [
  entry(),
  entry({ type: "docs", text: "Explains the 403 error.", author: "new-contributor", pr: 381, first_contribution: true }),
  entry({ type: "internal", text: "Plumbing." }),
]);

const mountDialog = async (path = "/keys") => {
  const router = await createTestRouter(path);
  const mounted = mountWithProviders(UpdatedDialog, {}, new QueryClient(), createPinia(), [router]);
  await flushPromises();
  return { ...mounted, router };
};

const pressEscape = async () => {
  document.activeElement?.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  await flushPromises();
};

describe("UpdatedDialog", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    localStorage.clear();
    api.changelog.mockReset();
    api.changelog.mockResolvedValue(UPDATE);
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("stays hidden on the first visit and remembers the version", async () => {
    await mountDialog();

    expect(isDialogOpen()).toBe(false);
    expect(localStorage.getItem(SEEN_KEY)).toBe("1.9.0");
  });

  it("shows what changed after an update", async () => {
    localStorage.setItem(SEEN_KEY, "1.8.1");

    await mountDialog();

    const shown = dialog();
    expect(shown.querySelector("h2")?.textContent?.trim()).toBe("SyncYomi is now on v1.9.0");
    expect(shown.getAttribute("aria-labelledby")).toBeTruthy();
    expect(document.getElementById(shown.getAttribute("aria-describedby") ?? "")?.textContent).toContain(
      "You were on v1.8.1. Here is what changed.",
    );
    expect(shown.textContent).toContain("Updated");
    expect([...shown.querySelectorAll("h3")].map((h) => h.textContent?.trim())).toEqual(["New", "Documentation"]);
    expect(shown.textContent).toContain("First contribution");
    expect(shown.textContent).not.toContain("Plumbing.");
    expect(shown.textContent?.replace(/\s+/g, " ")).toContain(
      "Thanks to @kaiserbh and @new-contributor for this release.",
    );
  });

  it("moves focus into the dialog when it opens", async () => {
    localStorage.setItem(SEEN_KEY, "1.8.1");

    await mountDialog();

    expect(dialog().contains(document.activeElement)).toBe(true);
  });

  it("closes with Got it and shows only once", async () => {
    localStorage.setItem(SEEN_KEY, "1.8.1");
    await mountDialog();

    findButton("Got it", dialog()).click();
    await flushPromises();

    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
    expect(localStorage.getItem(SEEN_KEY)).toBe("1.9.0");
  });

  it("puts focus on the page heading when nothing had focus before it opened", async () => {
    localStorage.setItem(SEEN_KEY, "1.8.1");
    const main = document.createElement("main");
    main.id = "main-content";
    const heading = document.createElement("h1");
    heading.tabIndex = -1;
    heading.textContent = "API keys";
    main.append(heading);
    document.body.append(main);
    await mountDialog();

    findButton("Got it", dialog()).click();
    await flushPromises();

    await vi.waitFor(() => expect(document.activeElement?.textContent).toBe("API keys"));
  });

  it("remembers the version when closed with Escape", async () => {
    localStorage.setItem(SEEN_KEY, "1.8.1");
    await mountDialog();

    await pressEscape();

    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
    expect(localStorage.getItem(SEEN_KEY)).toBe("1.9.0");
  });

  it("goes to every release and closes", async () => {
    localStorage.setItem(SEEN_KEY, "1.8.1");
    const { router } = await mountDialog();

    const seeAll = [...dialog().querySelectorAll("a")].find((a) => a.textContent?.trim() === "See all releases");
    expect(seeAll?.getAttribute("href")).toBe("/whats-new");
    seeAll?.click();
    await flushPromises();

    expect(router.currentRoute.value.path).toBe("/whats-new");
    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
    expect(localStorage.getItem(SEEN_KEY)).toBe("1.9.0");
  });

  it("lists every skipped release under its own version heading", async () => {
    localStorage.setItem(SEEN_KEY, "1.8.0");
    api.changelog.mockResolvedValue({
      current_version: "1.9.0",
      releases: [
        { version: "1.9.0", date: "2026-12-06", entries: [entry()] },
        { version: "1.8.1", date: "2026-12-03", entries: [entry({ type: "fix", text: "A fix.", author: "other" })] },
        { version: "1.8.0", date: "2026-12-02", entries: [entry({ text: "Already seen." })] },
      ],
    });

    await mountDialog();

    const shown = dialog();
    expect([...shown.querySelectorAll("h3")].map((h) => h.textContent?.trim())).toEqual(["v1.9.0", "v1.8.1"]);
    expect([...shown.querySelectorAll("h4")].map((h) => h.textContent?.trim())).toEqual(["New", "Fixed"]);
    expect(shown.textContent).toContain("A fix.");
    expect(shown.textContent).not.toContain("Already seen.");
    expect(shown.textContent?.replace(/\s+/g, " ")).toContain(
      "Thanks to @kaiserbh and @other for these releases.",
    );
  });

  it("links to the earlier releases it leaves out", async () => {
    localStorage.setItem(SEEN_KEY, "1.0.0");
    const versions = ["1.9.0", "1.8.0", "1.7.0", "1.6.0", "1.5.0", "1.4.0", "1.3.0", "1.0.0"];
    api.changelog.mockResolvedValue({
      current_version: "1.9.0",
      releases: versions.map((version) => ({ version, date: "2026-12-01", entries: [entry()] })),
    });

    await mountDialog();

    const shown = dialog();
    expect(shown.querySelectorAll("h3")).toHaveLength(5);
    const earlier = [...shown.querySelectorAll("a")].find((a) => a.textContent?.includes("earlier releases"));
    expect(earlier?.textContent?.trim()).toBe("And 2 earlier releases");
    expect(earlier?.getAttribute("href")).toBe("/whats-new");
  });

  it("remembers silently when the first page after an update is what's new", async () => {
    localStorage.setItem(SEEN_KEY, "1.8.1");

    await mountDialog("/whats-new");

    expect(isDialogOpen()).toBe(false);
    expect(localStorage.getItem(SEEN_KEY)).toBe("1.9.0");
  });

  it("does nothing on a development build", async () => {
    localStorage.setItem(SEEN_KEY, "1.8.1");
    api.changelog.mockResolvedValue(history("dev", [entry()]));

    await mountDialog();

    expect(isDialogOpen()).toBe(false);
    expect(localStorage.getItem(SEEN_KEY)).toBe("1.8.1");
  });

  it("remembers silently when the update has only technical changes", async () => {
    localStorage.setItem(SEEN_KEY, "1.8.1");
    api.changelog.mockResolvedValue(history("1.9.0", [entry({ type: "internal" })]));

    await mountDialog();

    expect(isDialogOpen()).toBe(false);
    expect(localStorage.getItem(SEEN_KEY)).toBe("1.9.0");
  });

  it("never shows or throws when storage is blocked", async () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new DOMException("blocked", "SecurityError");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("blocked", "SecurityError");
    });

    await mountDialog();

    expect(isDialogOpen()).toBe(false);
  });

  it("waits for the release history before deciding", async () => {
    localStorage.setItem(SEEN_KEY, "1.8.1");
    api.changelog.mockReturnValue(new Promise(() => {}));

    await mountDialog();

    expect(isDialogOpen()).toBe(false);
    expect(localStorage.getItem(SEEN_KEY)).toBe("1.8.1");
  });

  it("does not open over a dialog the person already opened, and opens after the next page change", async () => {
    localStorage.setItem(SEEN_KEY, "1.8.1");
    const other = document.createElement("div");
    other.setAttribute("role", "dialog");
    document.body.append(other);
    const { router } = await mountDialog();
    expect(bodyText()).not.toContain("SyncYomi is now on");
    expect(localStorage.getItem(SEEN_KEY)).toBe("1.8.1");

    other.remove();
    await router.push("/logs");
    await flushPromises();

    expect(dialog().textContent).toContain("SyncYomi is now on v1.9.0");
  });
});
