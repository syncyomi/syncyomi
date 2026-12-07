import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia, setActivePinia } from "pinia";
import { ApiError } from "@/api/ApiError";
import { useAuthStore } from "@/store/auth/authStore";
import { bodyText, dialog, findButton, isDialogOpen, mountWithProviders } from "@/test/mountWithProviders";
import { createTestRouter } from "@/test/testRouter";

const { api } = vi.hoisted(() => {
  window.APP = { baseUrl: "/" };
  return {
    api: {
      keys: vi.fn(),
      createKey: vi.fn(),
      status: vi.fn(),
      devices: vi.fn(),
      capabilities: vi.fn(),
      passkeys: vi.fn(),
      notifications: vi.fn(),
      config: vi.fn(),
      latest: vi.fn(),
      updateStatus: vi.fn(),
      passkeysAvailable: vi.fn(),
    },
  };
});

vi.mock("@/api/APIClient", () => ({
  APIClient: {
    apikeys: { getAll: api.keys, create: api.createKey },
    sync: { status: api.status, devices: api.devices },
    auth: { capabilities: api.capabilities },
    passkeys: { list: api.passkeys },
    notifications: { getAll: api.notifications },
    config: { get: api.config },
    updates: { getLatestRelease: api.latest, getStatus: api.updateStatus },
  },
}));

vi.mock("@/utils/passkeys", () => ({ passkeysAvailable: api.passkeysAvailable }));

import OverviewView from "./OverviewView.vue";

const minutesAgo = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();

const apiKey = (name: string, key: string, created = "2026-12-01T10:00:00Z"): APIKey => ({
  name,
  key,
  scopes: [],
  created_at: new Date(created),
});

const status = (extra: Partial<SyncStatus> = {}): SyncStatus => ({
  last_synced_at: minutesAgo(2),
  last_event_at: minutesAgo(2),
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_device: "Pixel 9",
  last_message: "",
  last_protocol: "v2",
  data_size: 70 * 1024 ** 2,
  data_updated_at: minutesAgo(10),
  seq: 12,
  manga_count: 8827,
  payload_due_at: null,
  ...extra,
});

const device = (extra: Partial<SyncDevice> = {}): SyncDevice => ({
  id: 1,
  device_id: "pixel-9",
  device_name: "Pixel 9",
  display_name: "",
  app_name: "",
  app_version: "",
  last_seen: minutesAgo(2),
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_message: "",
  protocol: "v2",
  cursor: 12,
  created_at: minutesAgo(600),
  ...extra,
});

const TOO_LARGE = "The upload is larger than the server's limit. Raise syncMaxBodySizeMB on the server.";

const notFound = () => Promise.reject(new ApiError("", 404));

const mountPage = async () => {
  const pinia = createPinia();
  setActivePinia(pinia);
  useAuthStore().login("kaiser");
  const router = await createTestRouter("/overview");
  const mounted = mountWithProviders(OverviewView, {}, new QueryClient(), pinia, [router]);
  await flushPromises();
  return { ...mounted, router };
};

const h1 = (): string => document.querySelector("h1")?.textContent?.trim() ?? "";

const link = (name: string | RegExp, root: ParentNode = document.body): HTMLAnchorElement => {
  const found = [...root.querySelectorAll<HTMLAnchorElement>("a")].find((candidate) => {
    const label = (candidate.textContent ?? "").replace(/\s+/g, " ").trim();
    return typeof name === "string" ? label === name : name.test(label);
  });
  if (!found) throw new Error(`No link named ${String(name)}`);
  return found;
};

const hasLink = (name: string): boolean => {
  try {
    link(name);
    return true;
  } catch {
    return false;
  }
};

const progressbar = (name: string, root: ParentNode = document.body): HTMLElement => {
  const found = [...root.querySelectorAll<HTMLElement>("[role='progressbar']")].find(
    (candidate) => candidate.getAttribute("aria-label") === name,
  );
  if (!found) throw new Error(`No progress bar named ${name}`);
  return found;
};

const section = (heading: string): HTMLElement => {
  const title = [...document.querySelectorAll("h2")].find((h) => h.textContent?.trim() === heading);
  const container = title?.closest("section");
  if (!container) throw new Error(`No section titled ${heading}`);
  return container;
};

const tileCard = (label: string): Element | null =>
  [...document.querySelectorAll("[data-slot='card-description']")]
    .find((description) => description.textContent?.trim() === label)
    ?.closest("[data-slot='card']") ?? null;

const tile = (label: string): string => {
  const copy = tileCard(label)?.cloneNode(true);
  if (!(copy instanceof Element)) return "";
  copy.querySelectorAll("[aria-hidden='true']").forEach((hidden) => hidden.remove());
  return [...copy.querySelectorAll("[data-slot='card-header'] > *, [data-slot='card-footer']")]
    .map((part) => (part.textContent ?? "").replace(/\s+/g, " ").trim())
    .filter(Boolean)
    .join(" ");
};

describe("OverviewView", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(api).forEach((mock) => mock.mockReset());
    api.capabilities.mockResolvedValue({ passkeys: true });
    api.passkeys.mockResolvedValue([]);
    api.notifications.mockResolvedValue([]);
    api.config.mockResolvedValue({ version: "1.8.1", database_type: "postgres" });
    api.latest.mockResolvedValue(new Response(null, { status: 204 }));
    api.updateStatus.mockResolvedValue({ checked_at: null });
    api.passkeysAvailable.mockReturnValue(true);
    api.devices.mockResolvedValue([]);
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  describe("first run", () => {
    it("welcomes a new user and asks for an API key first", async () => {
      api.keys.mockResolvedValue([]);

      await mountPage();

      expect(h1()).toBe("Welcome to SyncYomi");
      const setup = section("Get set up");
      expect(setup.textContent).toContain("1 of 3 done");
      const bar = progressbar("Setup progress", setup);
      const share = Number(bar.getAttribute("aria-valuenow")) / Number(bar.getAttribute("aria-valuemax"));
      expect(share).toBeCloseTo(1 / 3);
      expect(bar.getAttribute("aria-valuetext")).toBe("1 of 3 done");
      expect(bodyText()).toContain("Two steps left to sync your library.");
      expect([...setup.querySelectorAll("li")].map((step) => step.querySelector(".sr-only")?.textContent)).toEqual([
        ", done",
        ", next",
        ", not yet",
      ]);
      expect(setup.textContent).toContain("Signed in as kaiser.");
      expect(findButton("Create key", setup)).toBeTruthy();
      expect(() => findButton("Connect device", setup)).toThrow();
      expect(setup.textContent).toContain("Available after you create a key.");
    });

    it("opens the new key dialog from the checklist", async () => {
      api.keys.mockResolvedValue([]);
      await mountPage();

      findButton("Create key").click();
      await flushPromises();

      expect(dialog().textContent).toContain("Create key");
    });

    it("keeps the checklist up while a new key loads and moves focus to the next step", async () => {
      api.keys.mockResolvedValue([]);
      let answerStatus: (value: unknown) => void = () => {};
      api.status.mockImplementation(
        () => new Promise((_resolve, reject) => (answerStatus = () => reject(new ApiError("", 404)))),
      );
      api.createKey.mockResolvedValue(undefined);
      await mountPage();

      findButton("Create key").click();
      await flushPromises();
      const name = dialog().querySelector("input");
      if (!name) throw new Error("No name field");
      name.value = "phone";
      name.dispatchEvent(new Event("input"));
      await flushPromises();
      api.keys.mockResolvedValue([apiKey("phone", "key-1")]);
      findButton("Create key", dialog()).click();
      await flushPromises();

      await vi.waitFor(() => expect(api.status).toHaveBeenCalledWith("key-1"));
      expect(section("Get set up").textContent).toContain("1 of 3 done");
      expect(document.querySelector("[aria-busy='true']")).toBeNull();

      answerStatus(null);
      await flushPromises();

      expect(section("Get set up").textContent).toContain("2 of 3 done");
      await vi.waitFor(() => expect(document.activeElement?.textContent?.trim()).toBe("Connect device"));
    });

    it("suggests a passkey, notifications and the reverse proxy guide when none are set up", async () => {
      api.keys.mockResolvedValue([]);

      await mountPage();

      expect(link(/^Add passkey/).getAttribute("href")).toBe("/settings");
      expect(link(/^Set up notifications/).getAttribute("href")).toBe("/notifications");
      const guide = link(/^Use a reverse proxy/);
      expect(guide.getAttribute("href")).toBe(
        "https://github.com/SyncYomi/SyncYomi#configuration-for-reverse-proxy-users",
      );
      expect(guide.getAttribute("target")).toBe("_blank");
    });

    it("leaves out the reverse proxy guide when the page is already on https", async () => {
      api.keys.mockResolvedValue([]);
      Reflect.get(window, "happyDOM").setURL("https://sync.example.com/overview");

      await mountPage();
      Reflect.get(window, "happyDOM").setURL("http://localhost:3000/");

      expect(bodyText()).not.toContain("Use a reverse proxy");
    });

    it("leaves out suggestions that are done or not possible", async () => {
      api.keys.mockResolvedValue([]);
      api.capabilities.mockResolvedValue({ passkeys: false });
      api.notifications.mockResolvedValue([{ id: 1, name: "Discord", enabled: true, type: "DISCORD", events: [] }]);

      await mountPage();

      expect(hasLink("Add passkey Sign in without your password.")).toBe(false);
      expect(bodyText()).not.toContain("Set up notifications");
      expect(bodyText()).toContain("Use a reverse proxy");
    });

    it("does not suggest a passkey to a user who has one", async () => {
      api.keys.mockResolvedValue([]);
      api.passkeys.mockResolvedValue([{ id: 1, name: "Laptop", created_at: minutesAgo(5), last_used_at: null }]);

      await mountPage();

      expect(bodyText()).not.toContain("Add passkey");
    });

    it("moves on to connecting a device once a key exists that nothing has used", async () => {
      api.keys.mockResolvedValue([
        apiKey("phone", "key-1", "2026-12-01T10:00:00Z"),
        apiKey("tablet", "key-2", "2026-12-02T10:00:00Z"),
      ]);
      api.status.mockImplementation(notFound);

      await mountPage();

      expect(h1()).toBe("Welcome to SyncYomi");
      const setup = section("Get set up");
      expect(setup.textContent).toContain("2 of 3 done");
      expect(setup.textContent).toContain('Created "tablet".');
      expect(bodyText()).toContain("One step left to sync your library.");
      expect(() => findButton("Create key", setup)).toThrow();

      findButton("Connect device", setup).click();
      await flushPromises();

      expect(dialog().textContent).toContain('Connect a device to "tablet"');
    });
  });

  describe("once a key has synced", () => {
    beforeEach(() => {
      api.keys.mockResolvedValue([apiKey("phone", "key-1"), apiKey("family", "key-2"), apiKey("e-reader", "key-3")]);
      api.status.mockImplementation((key: string) => {
        if (key === "key-1") {
          return Promise.resolve(status({ payload_due_at: new Date(Date.now() + 13 * 60_000 + 30_000).toISOString() }));
        }
        if (key === "key-2") {
          return Promise.resolve(
            status({
              last_synced_at: minutesAgo(600),
              last_event_at: minutesAgo(300),
              last_status: "error",
              last_event: "SYNC_FAILED",
              last_device: "Kindle",
              last_message: TOO_LARGE,
              manga_count: 313,
              data_size: 30 * 1024 ** 2,
            }),
          );
        }
        return notFound();
      });
      api.devices.mockImplementation((key: string) => {
        if (key === "key-1") {
          return Promise.resolve([
            device(),
            device({ id: 2, device_id: "tab", device_name: "Galaxy Tab S9", cursor: 9, last_seen: minutesAgo(180) }),
          ]);
        }
        if (key === "key-2") {
          return Promise.resolve([
            device({
              id: 3,
              device_id: "kindle",
              device_name: "Kindle",
              last_seen: minutesAgo(300),
              last_status: "error",
              last_message: TOO_LARGE,
            }),
          ]);
        }
        return Promise.resolve([]);
      });
    });

    it("shows the overview with a heading and its description", async () => {
      await mountPage();

      expect(h1()).toBe("Overview");
      expect(bodyText()).toContain("Your libraries and devices at a glance.");
      expect(document.querySelectorAll("h1")).toHaveLength(1);
    });

    it("explains the failed key in plain words and links to it", async () => {
      await mountPage();

      const banner = section("1 key needs attention");
      expect(banner.textContent?.replace(/\s+/g, " ")).toContain(
        '"family" failed to sync about 5 hours ago: the upload was over the size limit.',
      );
      expect(link("Open family", banner).getAttribute("href")).toBe("/keys?key=family");
    });

    it("sums up the last sync, devices, libraries and backups", async () => {
      await mountPage();

      expect(tile("Last sync")).toBe('Last sync 2 minutes ago Pixel 9 on "phone"');
      expect(tile("Devices")).toBe("Devices 3 2 up to date · 1 behind");
      expect(tile("Libraries")).toBe("Libraries 9,140 manga across 2 keys in use");
      expect(tile("Server backups")).toBe("Server backups 100.0 MB across 2 keys · next in 14 minutes");
    });

    it("lists each key with its devices, manga and health, linking to it", async () => {
      await mountPage();

      const rows = [...section("API keys").querySelectorAll("li")].map((row) =>
        (row.textContent ?? "").replace(/\s+/g, " ").trim(),
      );
      expect(rows).toEqual([
        "phone, 2 devices · 8,827 manga, In sync",
        "family, 1 device · 313 manga, Last sync failed",
        "e-reader, No devices, Not used yet",
      ]);
      expect(link(/^family/, section("API keys")).getAttribute("href")).toBe("/keys?key=family");
      expect(link(/^Manage/, section("API keys")).getAttribute("href")).toBe("/keys");
    });

    it("lists what each device did last, newest first", async () => {
      await mountPage();

      const lines = [...section("Recent activity").querySelectorAll("li")].map((row) =>
        [...row.children].map((part) => (part.textContent ?? "").replace(/\s+/g, " ").trim()).join(" "),
      );
      expect(lines).toEqual([
        "Pixel 9 synced to phone 2 minutes ago",
        "Galaxy Tab S9 synced to phone about 3 hours ago",
        "Kindle failed to sync to family about 5 hours ago · the upload was over the size limit",
      ]);
      expect(link("View logs").getAttribute("href")).toBe("/logs");
    });

    it("names the server version and database and links to its settings", async () => {
      await mountPage();

      const server = section("SyncYomi v1.8.1 · PostgreSQL");
      expect(link("Server settings", server).getAttribute("href")).toBe("/settings");
    });

    it("names SQLite when that is the database", async () => {
      api.config.mockResolvedValue({ version: "1.8.1", database_type: "sqlite" });

      await mountPage();

      expect(section("SyncYomi v1.8.1 · SQLite")).toBeTruthy();
    });

    it("says the server is on the latest version once a check has found nothing newer", async () => {
      api.updateStatus.mockResolvedValue({ checked_at: minutesAgo(60) });

      await mountPage();

      const server = section("SyncYomi v1.8.1 · PostgreSQL");
      expect(server.querySelector("p")?.textContent?.replace(/\s+/g, " ").trim()).toBe(
        "You are on the latest version. Checked about 1 hour ago.",
      );
    });

    it.each([
      ["no check has completed", () => api.updateStatus.mockResolvedValue({ checked_at: null })],
      ["the check time cannot be loaded", () => api.updateStatus.mockRejectedValue(new ApiError("", 500))],
      [
        "the latest release cannot be loaded",
        () => {
          api.updateStatus.mockResolvedValue({ checked_at: minutesAgo(60) });
          api.latest.mockRejectedValue(new ApiError("", 500));
        },
      ],
    ])("does not claim the version is current when %s", async (_, arrange) => {
      arrange();

      await mountPage();

      expect(section("SyncYomi v1.8.1 · PostgreSQL").textContent).not.toMatch(/latest|up to date/i);
    });

    it("links to what's new when a newer version is out", async () => {
      api.latest.mockResolvedValue({ tag_name: "v1.9.0", html_url: "https://github.com/SyncYomi/SyncYomi/releases/tag/v1.9.0" });
      api.updateStatus.mockResolvedValue({ checked_at: minutesAgo(60) });

      await mountPage();

      const server = section("SyncYomi v1.8.1 · PostgreSQL");
      expect(link("v1.9.0 available", server).getAttribute("href")).toBe("/whats-new");
      expect(server.textContent).not.toMatch(/latest version/i);
    });

    it("has no banner when nothing needs attention", async () => {
      api.status.mockImplementation((key: string) => (key === "key-3" ? notFound() : Promise.resolve(status())));

      await mountPage();

      expect(bodyText()).not.toContain("need attention");
      expect(bodyText()).not.toContain("needs attention");
    });

    it("says when a key's status could not be loaded", async () => {
      api.status.mockImplementation((key: string) =>
        key === "key-3" ? Promise.reject(new ApiError("", 500)) : Promise.resolve(status()),
      );

      await mountPage();

      const banner = section("1 key needs attention");
      expect(banner.textContent).toContain('Could not load the status of "e-reader". Retrying.');
      expect(link("Open e-reader", banner).getAttribute("href")).toBe("/keys?key=e-reader");
    });
  });

  describe("while statuses or devices load or fail", () => {
    beforeEach(() => {
      api.keys.mockResolvedValue([apiKey("phone", "key-1"), apiKey("family", "key-2")]);
      api.devices.mockResolvedValue([device()]);
    });

    it("shows no partial sums while a status is still loading, and says the tiles are loading", async () => {
      api.status.mockImplementation((key: string) =>
        key === "key-1" ? Promise.resolve(status()) : new Promise(() => {}),
      );

      await mountPage();

      expect(tile("Libraries")).toBe("Libraries Loading");
      expect(tile("Last sync")).toBe("Last sync Loading");
      expect(tile("Devices")).toBe("Devices Loading");
    });

    it("says how many keys it could not count", async () => {
      api.status.mockImplementation((key: string) =>
        key === "key-1" ? Promise.resolve(status()) : Promise.reject(new ApiError("", 500)),
      );

      await mountPage();

      expect(tile("Libraries")).toBe("Libraries 8,827 manga across 1 key in use · 1 key not counted");
    });

    it("says device activity could not be loaded instead of claiming nothing synced", async () => {
      api.status.mockResolvedValue(status());
      api.devices.mockRejectedValue(new Error("offline"));

      await mountPage();

      expect(section("Recent activity").textContent).toContain("Could not load device activity.");
      expect(section("Recent activity").textContent).not.toContain("No activity yet.");
      expect(tile("Devices")).toBe("Devices 0 2 keys not counted");
    });
  });

  it("offers a retry when the keys cannot be loaded", async () => {
    api.keys.mockRejectedValueOnce(new Error("offline"));
    api.keys.mockResolvedValueOnce([]);
    await mountPage();
    expect(bodyText()).toContain("Could not load the API keys.");

    findButton("Try again").click();
    await flushPromises();

    expect(h1()).toBe("Welcome to SyncYomi");
    expect(isDialogOpen()).toBe(false);
  });
});
