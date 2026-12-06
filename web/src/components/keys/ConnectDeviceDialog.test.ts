import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { reactive } from "vue";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia } from "pinia";
import Qrcode from "qrcode.vue";
import { ApiError } from "@/api/ApiError";
import { dialog, findButton, isDialogOpen, mountWithProviders } from "@/test/mountWithProviders";
import { createTestRouter } from "@/test/testRouter";

const { sync } = vi.hoisted(() => {
  window.APP = { baseUrl: "/" };
  return { sync: { status: vi.fn(), devices: vi.fn() } };
});

vi.mock("@/api/APIClient", () => ({ APIClient: { sync } }));

import ConnectDeviceDialog from "./ConnectDeviceDialog.vue";

const KEY = "0123456789abcdef0123456789ab3f9a";

const device = (extra: Partial<SyncDevice> = {}): SyncDevice => ({
  id: 1,
  device_id: "tablet",
  device_name: "Tablet",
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

const mountDialog = async () => {
  const router = await createTestRouter("/keys");
  const props = reactive({
    apiKey: { name: "phone", key: KEY, scopes: [], created_at: new Date() },
    open: true,
    "onUpdate:open": vi.fn((next: boolean) => {
      props.open = next;
    }),
  });
  const mounted = mountWithProviders(ConnectDeviceDialog, props, new QueryClient(), createPinia(), [router]);
  await flushPromises();
  return { ...mounted, props };
};

const liveText = (): string =>
  [...dialog().querySelectorAll("[role='status']")].map((region) => region.textContent?.trim() ?? "").join("|");

const box = (): string => dialog().querySelector("[data-connection]")?.getAttribute("data-connection") ?? "";

const poll = async (ms = 3_000) => {
  await vi.advanceTimersByTimeAsync(ms);
  await flushPromises();
};

describe("ConnectDeviceDialog", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    document.body.replaceChildren();
    sync.status.mockReset();
    sync.devices.mockReset();
    sync.status.mockResolvedValue(status());
    sync.devices.mockResolvedValue([device()]);
  });

  afterEach(() => {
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
    expect(box()).toBe("waiting");
    expect(liveText()).not.toContain("connected");

    sync.devices.mockResolvedValue([device({ id: 9, device_id: "pixel", device_name: "Pixel 9", last_seen: "2026-12-06T12:00:00Z" }), device()]);
    sync.status.mockResolvedValue(status({ last_device: "Pixel 9", manga_count: 8827 }));
    await poll();

    expect(box()).toBe("connected");
    expect(dialog().textContent).toContain("Pixel 9 is connected");
    expect(dialog().textContent).toContain('The library on "phone" has 8,827 manga.');
    expect(liveText()).toContain("Pixel 9 is connected");
  });

  it("notices the first sync of a key nothing had used", async () => {
    sync.status.mockRejectedValue(new ApiError("", 404));
    sync.devices.mockResolvedValue([]);
    await mountDialog();

    sync.status.mockResolvedValue(status({ last_device: "Kindle" }));
    await poll();

    expect(box()).toBe("connected");
    expect(dialog().textContent).toContain("Kindle is connected");
    expect(dialog().textContent).toContain('It reached the server with the key "phone".');
  });

  it("says when the new device reached the server but its sync failed", async () => {
    await mountDialog();

    sync.devices.mockResolvedValue([
      device({ id: 4, device_name: "Kindle", last_status: "error", last_message: "request body too large" }),
      device(),
    ]);
    await poll();

    expect(box()).toBe("failed");
    expect(liveText()).toContain("Kindle reached the server, but its sync failed");
    expect(dialog().textContent).toContain("Kindle's library is too big for this server's upload limit");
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
    expect(box()).toBe("timed-out");
    expect(liveText()).toContain("Still waiting. Check the address and key in the app, then tap Sync now.");

    findButton("Keep waiting", dialog()).click();
    await poll();

    expect(box()).toBe("waiting");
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

  it("closes with Done", async () => {
    const { props } = await mountDialog();

    findButton("Done", dialog()).click();
    await flushPromises();

    expect(props.open).toBe(false);
  });
});
