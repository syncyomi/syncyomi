import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { bodyText, findButton, mountWithProviders } from "@/test/mountWithProviders";

const { api } = vi.hoisted(() => {
  window.APP = { baseUrl: "/" };
  return { api: { files: vi.fn(), config: vi.fn() } };
});

vi.mock("@/api/APIClient", () => ({
  APIClient: { logs: { files: api.files }, config: { get: api.config } },
}));

import LogFiles from "./LogFiles.vue";

const config = (extra: Partial<Config> = {}): Config => ({
  host: "127.0.0.1",
  port: 8282,
  log_level: "INFO",
  log_path: "/config/logs/syncyomi.log",
  log_max_size: 50,
  log_max_backups: 3,
  base_url: "/",
  check_for_updates: false,
  version: "dev",
  commit: "",
  date: "",
  network_addresses: [],
  ...extra,
});

const mountFiles = async () => {
  const mounted = mountWithProviders(LogFiles);
  await flushPromises();
  return mounted;
};

describe("LogFiles", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    api.files.mockReset();
    api.config.mockReset();
    api.config.mockResolvedValue(config());
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("lists each file with its size and when it changed", async () => {
    api.files.mockResolvedValue({
      files: [
        { filename: "syncyomi.log", size: "49 kB", updated_at: new Date(Date.now() - 120_000).toISOString() },
      ],
      count: 1,
    });

    await mountFiles();

    const row = document.querySelector("li");
    expect(row?.textContent).toContain("syncyomi.log");
    expect(row?.textContent).toContain("49 kB");
    expect(row?.textContent).toContain("2 minutes ago");
    expect(bodyText()).toContain("Files rotate at 50 MB and the last 3 are kept.");
    expect(bodyText()).toContain(
      "Downloads hide API keys, tokens, passwords and notification addresses. Still check a file before you share it: the live view above and files read straight from disk are not filtered.",
    );
    expect(bodyText()).toContain("/config/logs/syncyomi.log");
  });

  it("downloads a file through the logs endpoint", async () => {
    api.files.mockResolvedValue({
      files: [{ filename: "syncyomi.log", size: "49 kB", updated_at: new Date().toISOString() }],
      count: 1,
    });
    const fetchMock = vi.fn().mockResolvedValue(new Response("log body", { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("URL", Object.assign(URL, { createObjectURL: vi.fn(() => "blob:log"), revokeObjectURL: vi.fn() }));
    const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
    await mountFiles();

    findButton("Download syncyomi.log").click();
    await flushPromises();

    expect(fetchMock).toHaveBeenCalledWith("/api/logs/files/syncyomi.log");
    expect(click).toHaveBeenCalled();
  });

  it("says so when a download fails", async () => {
    api.files.mockResolvedValue({
      files: [{ filename: "syncyomi.log", size: "49 kB", updated_at: new Date().toISOString() }],
      count: 1,
    });
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("nope", { status: 500 })));
    await mountFiles();

    findButton("Download syncyomi.log").click();
    await flushPromises();

    await vi.waitFor(() => expect(bodyText()).toContain("Could not download syncyomi.log. Try again."));
  });

  it("says older files are not kept when the server keeps none", async () => {
    api.config.mockResolvedValue(config({ log_max_backups: 0 }));
    api.files.mockResolvedValue({ files: [], count: 0 });

    await mountFiles();

    expect(bodyText()).toContain("Files rotate at 50 MB and older files are not kept.");
    expect(bodyText()).not.toContain("the last 0");
  });

  it("explains that file logging is off when the server has no log path", async () => {
    api.config.mockResolvedValue(config({ log_path: "" }));
    api.files.mockResolvedValue({ files: [], count: 0 });

    await mountFiles();

    expect(bodyText()).toContain("The server is not writing log files.");
  });

  it("says there are no files yet when logging to a file is on", async () => {
    api.files.mockResolvedValue({ files: [], count: 0 });

    await mountFiles();

    expect(bodyText()).toContain("No log files yet.");
  });

  it("offers a retry when the list cannot be loaded", async () => {
    api.files.mockRejectedValueOnce(new Error("offline"));
    api.files.mockResolvedValueOnce({ files: [], count: 0 });
    await mountFiles();
    expect(bodyText()).toContain("Could not load the log files.");

    findButton("Try again").click();
    await flushPromises();

    expect(bodyText()).toContain("No log files yet.");
  });
});
