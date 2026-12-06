import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia } from "pinia";
import { bodyText, findButton, mountWithProviders } from "@/test/mountWithProviders";
import { createTestRouter } from "@/test/testRouter";

const { api } = vi.hoisted(() => ({
  api: { getConfig: vi.fn(), updateConfig: vi.fn(), latest: vi.fn(), check: vi.fn() },
}));

vi.mock("@/api/APIClient", () => ({
  APIClient: {
    config: { get: api.getConfig, update: api.updateConfig },
    updates: { getLatestRelease: api.latest, check: api.check },
  },
}));

import ServerSettings from "./ServerSettings.vue";

const config = (extra: Partial<Config> = {}): Config => ({
  host: "0.0.0.0",
  port: 8282,
  log_level: "INFO",
  log_path: "",
  log_max_size: 50,
  log_max_backups: 3,
  base_url: "/",
  check_for_updates: true,
  version: "1.8.1",
  commit: "987f981c0ffee",
  date: "2026-12-03T10:00:00Z",
  network_addresses: [],
  database_type: "sqlite",
  public_url: "",
  ...extra,
});

const mountServer = async (queryClient = new QueryClient()) => {
  const router = await createTestRouter("/settings");
  const mounted = mountWithProviders(ServerSettings, {}, queryClient, createPinia(), [router]);
  await flushPromises();
  return mounted;
};

const row = (label: string): string => {
  const term = [...document.querySelectorAll("dt")].find((dt) => dt.textContent?.trim() === label);
  return term?.parentElement?.textContent ?? "";
};

const updatesSwitch = (): HTMLElement => {
  const element = document.querySelector<HTMLElement>("[role='switch']");
  if (!element) throw new Error("No update switch");
  return element;
};

describe("ServerSettings", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(api).forEach((mock) => mock.mockReset());
    api.getConfig.mockResolvedValue(config());
    api.latest.mockResolvedValue(new Response(null, { status: 204 }));
    api.check.mockResolvedValue(undefined);
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows the version, build and address the server reports", async () => {
    await mountServer();

    expect(row("Version")).toContain("v1.8.1");
    expect(row("Built")).toContain("3 December 2026");
    expect(row("Built")).toContain("987f981");
    expect(row("Address")).toContain("0.0.0.0:8282");
    expect(row("Address")).toContain("/");
    expect(row("Database")).toContain("SQLite");
    expect(bodyText()).toContain("Set in config.toml. Restart the server after changing them.");
  });

  it("names PostgreSQL when the server uses it", async () => {
    api.getConfig.mockResolvedValue(config({ database_type: "postgres" }));

    await mountServer();

    expect(row("Database")).toContain("PostgreSQL");
  });

  it("shows the public URL that notifications link to", async () => {
    api.getConfig.mockResolvedValue(config({ public_url: "https://sync.example.com" }));

    await mountServer();

    expect(row("Public URL").trim()).toBe("Public URLhttps://sync.example.com");
  });

  it("says the public URL is not set when the server has none", async () => {
    await mountServer();

    expect(row("Public URL").trim()).toBe("Public URLNot set");
  });

  it("makes no claim next to the version when no newer release is known", async () => {
    await mountServer();

    expect(row("Version").trim()).toBe("Versionv1.8.1");
    expect(row("Version")).not.toContain("Up to date");
  });

  it("makes no claim next to the version when the update check fails", async () => {
    api.latest.mockRejectedValue(new Error("offline"));

    await mountServer();

    expect(row("Version").trim()).toBe("Versionv1.8.1");
  });

  it("links to the what's new page when a newer version is out", async () => {
    api.latest.mockResolvedValue({
      tag_name: "v1.9.0",
      name: "v1.9.0",
      html_url: "https://github.com/SyncYomi/SyncYomi/releases/tag/v1.9.0",
    });

    await mountServer();

    const link = document.querySelector<HTMLAnchorElement>("dl a");
    expect(link?.textContent?.trim()).toBe("v1.9.0 available");
    expect(link?.getAttribute("href")).toBe("/whats-new");
    expect(link?.getAttribute("target")).toBeNull();
  });

  it.each(["javascript:alert(document.cookie)", "https://example.com/SyncYomi/releases/tag/v1.9.0"])(
    "never links the release page itself, here %s",
    async (url) => {
      api.latest.mockResolvedValue({ tag_name: "v1.9.0", name: "v1.9.0", html_url: url });

      await mountServer();

      expect(document.querySelector("dl a")?.getAttribute("href")).toBe("/whats-new");
    },
  );

  it("finds the version row by what it is, not by its label", async () => {
    api.latest.mockResolvedValue({
      tag_name: "v1.9.0",
      name: "v1.9.0",
      html_url: "https://github.com/SyncYomi/SyncYomi/releases/tag/v1.9.0",
    });

    await mountServer();

    expect(row("Version")).toContain("v1.9.0 available");
    expect(row("Built")).not.toContain("available");
  });

  it("does not claim the server is up to date when checks are off", async () => {
    api.getConfig.mockResolvedValue(config({ check_for_updates: false }));

    await mountServer();

    expect(row("Version")).not.toContain("Up to date");
  });

  it("names a development build", async () => {
    api.getConfig.mockResolvedValue(config({ version: "dev", commit: "", date: "" }));

    await mountServer();

    expect(row("Version")).toContain("dev");
    expect(row("Built")).toContain("Development build");
  });

  it.each(["dev", "develop", "master", "latest", ""])(
    "does not ask about updates for the %j build the server never checks",
    async (version) => {
      api.getConfig.mockResolvedValue(config({ version }));

      await mountServer();

      expect(api.latest).not.toHaveBeenCalled();
      expect(document.querySelector("dl a")).toBeNull();
    },
  );

  it("turns update checks off at once and refreshes the release note", async () => {
    api.updateConfig.mockImplementation(async (update: Partial<Config>) => {
      api.getConfig.mockResolvedValue(config(update));
    });
    const queryClient = new QueryClient();
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    await mountServer(queryClient);
    expect(updatesSwitch().getAttribute("aria-checked")).toBe("true");

    updatesSwitch().click();
    await flushPromises();

    expect(updatesSwitch().getAttribute("aria-checked")).toBe("false");
    expect(api.updateConfig).toHaveBeenCalledWith({ check_for_updates: false });
    expect(api.check).toHaveBeenCalled();
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["updates"] });
  });

  it("checks for updates again when turned on", async () => {
    api.getConfig.mockResolvedValue(config({ check_for_updates: false }));
    api.updateConfig.mockImplementation(async (update: Partial<Config>) => {
      api.getConfig.mockResolvedValue(config(update));
    });
    await mountServer();
    expect(updatesSwitch().getAttribute("aria-checked")).toBe("false");
    api.latest.mockClear();
    api.latest.mockResolvedValue({
      tag_name: "v1.9.0",
      name: "v1.9.0",
      html_url: "https://github.com/SyncYomi/SyncYomi/releases/tag/v1.9.0",
    });

    updatesSwitch().click();
    await flushPromises();

    expect(updatesSwitch().getAttribute("aria-checked")).toBe("true");
    expect(api.updateConfig).toHaveBeenCalledWith({ check_for_updates: true });
    expect(api.check).toHaveBeenCalledTimes(1);
    expect(api.latest).toHaveBeenCalled();
    expect(row("Version")).toContain("v1.9.0 available");
  });

  it("toggles update checks from the switch's label", async () => {
    api.updateConfig.mockResolvedValue(undefined);
    await mountServer();
    const label = [...document.querySelectorAll("label")].find(
      (candidate) => candidate.textContent?.trim() === "Check for updates",
    );

    label?.click();
    await flushPromises();

    expect(label?.htmlFor).toBe(updatesSwitch().id);
    expect(api.updateConfig).toHaveBeenCalledWith({ check_for_updates: false });
  });

  it("goes back when saving the update setting fails", async () => {
    api.updateConfig.mockRejectedValue(new Error("offline"));
    await mountServer();

    updatesSwitch().click();
    await flushPromises();

    await vi.waitFor(() => expect(updatesSwitch().getAttribute("aria-checked")).toBe("true"));
    await vi.waitFor(() =>
      expect(bodyText()).toContain("Could not change the update setting. Try again."),
    );
  });

  it("offers a retry when the server details cannot be loaded", async () => {
    api.getConfig.mockRejectedValueOnce(new Error("offline"));
    await mountServer();
    expect(bodyText()).toContain("Could not load the server details.");

    findButton("Try again").click();
    await flushPromises();

    expect(row("Version")).toContain("v1.8.1");
  });
});
