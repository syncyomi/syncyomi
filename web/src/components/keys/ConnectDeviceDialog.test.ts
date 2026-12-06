import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { reactive } from "vue";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia } from "pinia";
import Qrcode from "qrcode.vue";
import { ApiError } from "@/api/ApiError";
import { dialog, findButton, isDialogOpen, mountWithProviders } from "@/test/mountWithProviders";
import { createTestRouter } from "@/test/testRouter";

const { sync, config } = vi.hoisted(() => {
  window.APP = { baseUrl: "/" };
  return { sync: { status: vi.fn(), devices: vi.fn() }, config: { get: vi.fn() } };
});

vi.mock("@/api/APIClient", () => ({ APIClient: { sync, config } }));

import { CONFIG_KEY } from "@/api/configQueries";
import ConnectDeviceDialog from "./ConnectDeviceDialog.vue";

const KEY = "0123456789abcdef0123456789ab3f9a";

const device = (extra: Partial<SyncDevice> = {}): SyncDevice => ({
  id: 1,
  device_id: "tablet",
  device_name: "Tablet",
  display_name: "",
  app_name: "",
  app_version: "",
  last_seen: "2026-12-06T11:00:00Z",
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_message: "",
  protocol: "v2",
  cursor: 4,
  created_at: "2026-12-06T10:00:00Z",
  ...extra,
});

const status = (extra: Partial<SyncStatus> = {}): SyncStatus => ({
  last_synced_at: "2026-12-06T11:00:00Z",
  last_event_at: "2026-12-06T11:00:00Z",
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_device: "Tablet",
  last_message: "",
  data_size: 0,
  data_updated_at: null,
  ...extra,
});

const serverConfig = (networkAddresses: string[]): Config => ({
  host: "0.0.0.0",
  port: 8282,
  log_level: "INFO",
  log_path: "",
  log_max_size: 50,
  log_max_backups: 3,
  base_url: "/",
  check_for_updates: false,
  version: "dev",
  commit: "",
  date: "",
  network_addresses: networkAddresses,
});

const mountDialog = async (queryClient = new QueryClient()) => {
  const router = await createTestRouter("/keys");
  const props = reactive({
    apiKey: { name: "phone", key: KEY, scopes: [], created_at: new Date() },
    open: true,
    "onUpdate:open": vi.fn((next: boolean) => {
      props.open = next;
    }),
  });
  const mounted = mountWithProviders(ConnectDeviceDialog, props, queryClient, createPinia(), [router]);
  await flushPromises();
  return { ...mounted, props };
};

const liveText = (): string =>
  [...dialog().querySelectorAll("[role='status']")].map((region) => region.textContent?.trim() ?? "").join("|");

const WAITING = "Waiting for the device…";
const TIMED_OUT = "Still waiting. Check the address and key in the app, then tap Sync now.";
const TOO_LARGE = "The upload is larger than the server's limit. Raise syncMaxBodySizeMB on the server.";

const text = (): string => (dialog().textContent ?? "").replace(/\s+/g, " ");

const serverAddress = (): HTMLElement => {
  const term = [...dialog().querySelectorAll("dt")].find((dt) => dt.textContent?.trim() === "Server address");
  const definition = term?.nextElementSibling;
  if (!(definition instanceof HTMLElement)) throw new Error("No server address in the dialog");
  return definition;
};

const copyableAddresses = (): string[] =>
  [...serverAddress().querySelectorAll("code")].map((code) => code.textContent?.trim() ?? "");

const visitAt = (url: string) => {
  Reflect.get(window, "happyDOM").setURL(url);
};

const poll = async (ms = 3_000) => {
  await vi.advanceTimersByTimeAsync(ms);
  await flushPromises();
};

describe("ConnectDeviceDialog", () => {
  beforeEach(() => {
    visitAt("http://192.168.1.20:8282/keys");
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-12-06T12:30:00Z"));
    document.body.replaceChildren();
    sync.status.mockReset();
    sync.devices.mockReset();
    sync.status.mockResolvedValue(status());
    sync.devices.mockResolvedValue([device()]);
    config.get.mockReset();
    config.get.mockResolvedValue(serverConfig([]));
  });

  afterEach(() => {
    visitAt("http://localhost:3000/");
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("walks through the three steps for the key", async () => {
    const { wrapper } = await mountDialog();

    expect(dialog().getAttribute("aria-labelledby")).toBeTruthy();
    expect(dialog().querySelector("h2")?.textContent?.trim()).toBe('Connect a device to "phone"');
    expect([...dialog().querySelectorAll("ol > li h3")].map((h) => h.textContent?.trim())).toEqual([
      "Open the sync settings in the app",
      "Scan this code, or type the two values",
      'Tap "Sync now" in the app',
    ]);
    expect(dialog().textContent).toContain(
      "On the device, go to Settings, then Data and storage, and pick SyncYomi as the sync service.",
    );
    expect(wrapper.findComponent(Qrcode).props("value")).toBe(KEY);
  });

  it("waits until a device that was not there before syncs, then says so once", async () => {
    await mountDialog();
    expect(text()).toContain(WAITING);
    expect(liveText()).not.toContain("connected");

    sync.devices.mockResolvedValue([device({ id: 9, device_id: "pixel", device_name: "Pixel 9", last_seen: "2026-12-06T12:00:00Z" }), device()]);
    sync.status.mockResolvedValue(status({ last_device: "Pixel 9", manga_count: 8827 }));
    await poll();

    expect(text()).not.toContain(WAITING);
    expect(dialog().textContent).toContain("Pixel 9 is connected");
    expect(dialog().textContent).toContain('The library on "phone" has 8,827 manga.');
    expect(liveText()).toContain("Pixel 9 is connected");
    expect(dialog().querySelector("[role='alert']")).toBeNull();
  });

  it("notices the first sync of a key nothing had used", async () => {
    sync.status.mockRejectedValue(new ApiError("", 404));
    sync.devices.mockResolvedValue([]);
    await mountDialog();

    sync.status.mockResolvedValue(status({ last_device: "Kindle" }));
    await poll();

    expect(liveText()).toContain("Kindle is connected");
    expect(dialog().textContent).toContain('It reached the server with the key "phone".');
  });

  it("says when the new device reached the server but its sync failed", async () => {
    await mountDialog();

    sync.devices.mockResolvedValue([
      device({ id: 4, device_name: "Kindle", last_status: "error", last_message: TOO_LARGE }),
      device(),
    ]);
    await poll();

    expect(liveText()).toContain("Kindle reached the server, but its sync failed");
    expect(dialog().textContent).toContain("Kindle's library is too big for the upload size limit");
  });

  it("asks every three seconds while open and stops when closed", async () => {
    const { props } = await mountDialog();
    const before = sync.devices.mock.calls.length;

    await poll();
    expect(sync.devices.mock.calls.length).toBe(before + 1);

    props.open = false;
    await flushPromises();
    await poll(30_000);
    expect(isDialogOpen()).toBe(false);
    expect(sync.devices.mock.calls.length).toBe(before + 1);
  });

  it("stops asking after ten minutes and offers to keep waiting", async () => {
    await mountDialog();

    await poll(10 * 60_000);
    const calls = sync.devices.mock.calls.length;
    await poll(30_000);

    expect(sync.devices.mock.calls.length).toBe(calls);
    expect(text()).toContain(TIMED_OUT);
    expect(liveText()).toContain("Still waiting. Check the address and key in the app, then tap Sync now.");

    findButton("Keep waiting", dialog()).click();
    await poll();

    expect(text()).toContain(WAITING);
    expect(text()).not.toContain(TIMED_OUT);
    expect(document.activeElement?.textContent).toContain(WAITING);
    expect(sync.devices.mock.calls.length).toBe(calls + 1);
  });

  it("opens a short troubleshooting list from the footer", async () => {
    await mountDialog();
    const toggle = findButton("It is not connecting", dialog());
    expect(toggle.getAttribute("aria-expanded")).toBe("false");

    toggle.click();
    await flushPromises();

    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    const help = document.getElementById(toggle.getAttribute("aria-controls") ?? "");
    expect(help?.textContent).toContain("https://");
    expect(help?.querySelector("a")?.getAttribute("href")).toBe("/logs");
  });

  it("labels the server address and the key for screen readers and offers both to copy", async () => {
    await mountDialog();

    const terms = [...dialog().querySelectorAll("dt")];
    expect(terms.map((term) => term.textContent?.trim())).toEqual(["Server address", "API key"]);
    expect(terms[0]?.nextElementSibling?.textContent).toContain("http://192.168.1.20:8282");
    expect(findButton(/^Copy\sserver address/, dialog())).toBeTruthy();
    expect(findButton(/^Copy\sAPI key/, dialog())).toBeTruthy();
  });

  it("does not offer this computer's own address to a phone", async () => {
    visitAt("http://localhost:8282/keys");

    await mountDialog();

    expect(dialog().querySelector("[role='note']")?.textContent?.trim()).toBe(
      "A phone can't reach localhost. Use this server's network address or domain.",
    );
    expect(() => findButton(/^Copy\sserver address/, dialog())).toThrow();
    expect(serverAddress().querySelector("code")).toBeNull();
    expect(text()).not.toContain("192.168.1.20");
  });

  it("offers the network address the server found when opened on localhost", async () => {
    visitAt("http://localhost:8282/keys");
    config.get.mockResolvedValue(serverConfig(["192.168.0.14"]));

    await mountDialog();

    expect(copyableAddresses()).toEqual(["http://192.168.0.14:8282"]);
    expect(findButton(/^Copy\sserver address$/, dialog())).toBeTruthy();
    expect(serverAddress().textContent).toContain("This computer's address on your network.");
    expect(serverAddress().textContent).not.toContain("Or, on another network:");
    expect(dialog().querySelector("[role='note']")).toBeNull();
    expect(text()).not.toContain("192.168.1.20");
  });

  it("lists the other addresses the server found under the first", async () => {
    visitAt("http://127.0.0.1:8282/keys");
    config.get.mockResolvedValue(serverConfig(["192.168.0.14", "10.0.0.5", "100.101.102.103"]));

    await mountDialog();

    expect(copyableAddresses()).toEqual([
      "http://192.168.0.14:8282",
      "http://10.0.0.5:8282",
      "http://100.101.102.103:8282",
    ]);
    expect(serverAddress().textContent).toContain("Or, on another network:");
    const copyButtons = [...serverAddress().querySelectorAll("button")].map((button) => button.textContent?.trim());
    expect(copyButtons).toHaveLength(3);
    expect(new Set(copyButtons).size).toBe(3);
  });

  it("shows the address from the config it already has without waiting for a fresh one", async () => {
    visitAt("http://localhost:8282/keys");
    const queryClient = new QueryClient();
    queryClient.setQueryData(CONFIG_KEY, serverConfig(["192.168.0.14"]));
    config.get.mockReturnValue(new Promise(() => {}));

    await mountDialog(queryClient);

    expect(copyableAddresses()).toEqual(["http://192.168.0.14:8282"]);
    expect(dialog().querySelector("[role='note']")).toBeNull();
  });

  it("explains that a phone can't reach localhost while the server's addresses are unknown", async () => {
    visitAt("http://localhost:8282/keys");
    config.get.mockRejectedValue(new ApiError("", 500));

    await mountDialog();

    expect(dialog().querySelector("[role='note']")?.textContent).toContain("A phone can't reach localhost.");
    expect(() => findButton(/^Copy\sserver address/, dialog())).toThrow();
  });

  it("offers the address the page was opened on even when the server found others", async () => {
    config.get.mockResolvedValue(serverConfig(["10.0.0.5"]));

    await mountDialog();

    expect(copyableAddresses()).toEqual(["http://192.168.1.20:8282"]);
  });

  it("keeps lists announced as lists once their markers are gone", async () => {
    await mountDialog();

    expect(dialog().querySelector("ol")?.getAttribute("role")).toBe("list");
  });

  it("does not take a device that connects while the first check fails as one that was already there", async () => {
    const queryClient = new QueryClient();
    queryClient.setQueryData(["syncDevices", KEY], [device()]);
    queryClient.setQueryData(["syncStatus", KEY], status());
    sync.devices.mockRejectedValueOnce(new Error("offline"));
    await mountDialog(queryClient);
    expect(text()).toContain(WAITING);

    sync.devices.mockResolvedValue([device({ id: 9, device_id: "pixel", device_name: "Pixel 9" }), device()]);
    await poll();

    expect(liveText()).toContain("Pixel 9 is connected");
  });

  it("takes a device created after the dialog opened as new even when a failed first check let it into the starting list", async () => {
    sync.devices.mockRejectedValueOnce(new Error("offline"));
    await mountDialog();

    sync.devices.mockResolvedValue([
      device({ id: 12, device_id: "kindle", device_name: "Kindle", created_at: "2026-12-06T12:30:02Z" }),
      device(),
    ]);
    await poll();

    expect(liveText()).toContain("Kindle is connected");
  });

  it("takes the first device list it loads as the starting point when nothing was loaded before", async () => {
    sync.devices.mockRejectedValueOnce(new Error("offline"));
    await mountDialog();

    sync.devices.mockResolvedValue([device()]);
    await poll();
    expect(text()).toContain(WAITING);

    sync.devices.mockResolvedValue([device({ id: 12, device_id: "kindle", device_name: "Kindle" }), device()]);
    await poll();

    expect(liveText()).toContain("Kindle is connected");
  });

  it("closes with Done", async () => {
    const { props } = await mountDialog();

    findButton("Done", dialog()).click();
    await flushPromises();

    expect(props.open).toBe(false);
  });
});
