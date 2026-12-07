import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { createPinia } from "pinia";
import { createTestRouter } from "@/test/testRouter";
import { ApiError } from "@/api/ApiError";
import { syncKeys } from "@/api/syncQueries";
import { bodyText, dialog, findButton, isDialogOpen, mountWithProviders } from "@/test/mountWithProviders";

const { sync } = vi.hoisted(() => ({
  sync: {
    status: vi.fn(),
    devices: vi.fn(),
    history: vi.fn(),
    log: vi.fn(),
    restore: vi.fn(),
    deleteDevice: vi.fn(),
    renameDevice: vi.fn(),
    downloadHistoryUrl: vi.fn((key: string, id: number) => `/api/sync/admin/${key}/history/${id}/download`),
  },
}));

vi.mock("@/api/APIClient", () => ({ APIClient: { sync } }));

import KeyDetails from "./KeyDetails.vue";

const device = (extra: Partial<SyncDevice> = {}): SyncDevice => ({
  id: 1,
  device_id: "tab-s9",
  device_name: "Galaxy Tab S9",
  display_name: "",
  app_name: "",
  app_version: "",
  last_seen: "2026-12-06T09:00:00Z",
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_message: "",
  protocol: "v2",
  cursor: 12,
  created_at: "2026-12-01T09:00:00Z",
  ...extra,
});

const status = (extra: Partial<SyncStatus> = {}): SyncStatus => ({
  last_synced_at: "2026-12-06T09:00:00Z",
  last_event_at: "2026-12-06T09:00:00Z",
  last_event: "SYNC_SUCCESS",
  last_status: "success",
  last_device: "Galaxy Tab S9",
  last_message: "",
  last_protocol: "v2",
  data_size: 0,
  data_updated_at: null,
  seq: 12,
  ...extra,
});

const TOO_LARGE = "The upload is larger than the server's limit. Raise syncMaxBodySizeMB on the server.";

const deviceRows = (): HTMLElement[] => {
  const heading = [...document.querySelectorAll("h3")].find((h) => h.textContent?.trim() === "Devices");
  return [...(heading?.parentElement?.querySelectorAll<HTMLElement>("[role='listitem']") ?? [])];
};

const nameInput = (): HTMLInputElement => {
  const label = [...dialog().querySelectorAll("label")].find((candidate) => candidate.textContent?.trim() === "Name");
  const input = label ? document.getElementById(label.htmlFor) : null;
  if (!(input instanceof HTMLInputElement)) throw new Error("No input labelled Name");
  return input;
};

const typeName = async (value: string) => {
  const input = nameInput();
  input.value = value;
  input.dispatchEvent(new Event("input"));
  await flushPromises();
};

const submitDialog = async () => {
  dialog().querySelector("form")?.requestSubmit();
  await flushPromises();
};

let unmount = () => {};

const mountWith = async (devices: SyncDevice[], keyStatus: SyncStatus = status()) => {
  sync.status.mockResolvedValue(keyStatus);
  sync.devices.mockResolvedValue(devices);
  sync.history.mockResolvedValue([]);
  const router = await createTestRouter("/keys");
  const mounted = mountWithProviders(KeyDetails, { keyValue: "key1" }, new QueryClient(), createPinia(), [router]);
  unmount = () => mounted.wrapper.unmount();
  await flushPromises();
  return mounted;
};

const openRename = async (name: string) => {
  findButton(`Rename ${name}`).click();
  await flushPromises();
  await vi.waitFor(() => expect(isDialogOpen()).toBe(true));
};

describe("device rows", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(sync).forEach((mock) => mock.mockReset());
    sync.log.mockResolvedValue({ entries: [], next_before: null });
    vi.useFakeTimers({ toFake: ["Date"], now: new Date("2026-12-06T12:00:00Z") });
  });

  afterEach(() => {
    unmount();
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("starts the time line with the app and version a device reports", async () => {
    await mountWith([
      device({ app_name: "TachiyomiSY", app_version: "1.12.0" }),
      device({ id: 2, device_id: "kindle", device_name: "Kindle", app_name: "Mihon" }),
      device({ id: 3, device_id: "old", device_name: "Old tablet" }),
    ]);

    const [tablet, kindle, old] = deviceRows();
    expect(tablet?.textContent).toMatch(/TachiyomiSY 1\.12\.0 · Last seen about 3 hours ago/);
    expect(kindle?.textContent).toMatch(/Mihon · Last seen about 3 hours ago/);
    expect(old?.textContent).toMatch(/Last seen about 3 hours ago/);
    expect(old?.textContent).not.toContain(" · Last seen");
  });

  it("shows the device ID on its own line under the time", async () => {
    await mountWith([device({ app_name: "TachiyomiSY", app_version: "1.12.0" })]);

    const row = deviceRows()[0];
    const id = row?.querySelector("code");
    expect(id?.textContent).toBe("tab-s9");
    expect(id?.parentElement?.textContent?.replace(/\s+/g, " ").trim()).toBe("ID tab-s9");
    expect(row?.textContent).not.toContain("ID:");
  });

  it("lists the status badge before the row's buttons", async () => {
    await mountWith([device()]);

    const row = deviceRows()[0];
    const order = [...(row?.querySelectorAll("[data-slot='badge'], button") ?? [])].map((element) =>
      element.textContent?.trim(),
    );
    expect(order).toEqual(["Up to date", "Rename", "Forget"]);
  });

  it("keeps Rename and Forget together when the row's actions wrap", async () => {
    await mountWith([device()]);

    const rename = findButton("Rename Galaxy Tab S9");
    const forget = findButton("Forget Galaxy Tab S9");
    expect(rename.parentElement).toBe(forget.parentElement);
    expect(rename.parentElement?.classList.contains("flex-nowrap")).toBe(true);
  });

  it("drops the update hint once the device with the newer app is forgotten", async () => {
    const ahead = device({ app_name: "TachiyomiSY", app_version: "1.12.1" });
    const behind = device({
      id: 2,
      device_id: "old",
      device_name: "Old tablet",
      app_name: "TachiyomiSY",
      app_version: "1.12.0",
    });
    await mountWith([ahead, behind]);
    expect(findButton(/^Update the app\s+on Old tablet$/)).toBeTruthy();
    sync.deleteDevice.mockResolvedValue(undefined);
    sync.devices.mockResolvedValue([behind]);

    findButton("Forget Galaxy Tab S9").click();
    await flushPromises();
    findButton("Forget device", dialog()).click();
    await flushPromises();

    await vi.waitFor(() => expect(deviceRows()).toHaveLength(1));
    expect(() => findButton(/^Update the app/)).toThrow();
  });

  it("reloads the sync history after a device is forgotten, so its rows show the reported name", async () => {
    await mountWith([device()]);
    sync.deleteDevice.mockResolvedValue(undefined);
    sync.devices.mockResolvedValue([]);
    sync.log.mockClear();

    findButton("Forget Galaxy Tab S9").click();
    await flushPromises();
    findButton("Forget device", dialog()).click();
    await flushPromises();

    await vi.waitFor(() => expect(sync.log).toHaveBeenCalledWith("key1", { filter: "all" }));
  });

  it("reloads the sync history after a rename, so its rows show the new name", async () => {
    await mountWith([device()]);
    sync.renameDevice.mockResolvedValue(device({ display_name: "Kitchen tablet" }));
    sync.devices.mockResolvedValue([device({ display_name: "Kitchen tablet" })]);
    await openRename("Galaxy Tab S9");
    sync.log.mockClear();

    await typeName("Kitchen tablet");
    await submitDialog();

    await vi.waitFor(() => expect(sync.log).toHaveBeenCalledWith("key1", { filter: "all" }));
  });

  it("shows a device by the name it was given", async () => {
    await mountWith([device({ display_name: "Kitchen tablet" })]);

    expect(deviceRows()[0]?.textContent).toContain("Kitchen tablet");
    expect(findButton("Rename Kitchen tablet")).toBeTruthy();
    expect(findButton("Forget Kitchen tablet")).toBeTruthy();
  });

  it("explains why a device should update the app from its badge", async () => {
    await mountWith([
      device({ app_name: "TachiyomiSY", app_version: "1.12.1" }),
      device({ id: 2, device_id: "old", device_name: "Old tablet", app_name: "TachiyomiSY", app_version: "1.12.0" }),
    ]);

    findButton(/^Update the app\s+on Old tablet$/).click();
    await flushPromises();

    expect(bodyText()).toContain("TachiyomiSY 1.12.1 is on another device.");
    expect(deviceRows()[0]?.textContent).not.toContain("Update the app");
  });

  it("names the failing device by the name it was given in the failure panel", async () => {
    await mountWith(
      [device({ display_name: "Kitchen tablet", last_status: "error" })],
      status({ last_status: "error", last_message: TOO_LARGE }),
    );

    expect(document.querySelector("[data-failure-panel]")?.textContent).toContain("Kitchen tablet's library");
  });
});

describe("renaming a device", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(sync).forEach((mock) => mock.mockReset());
    sync.log.mockResolvedValue({ entries: [], next_before: null });
  });

  afterEach(() => {
    unmount();
    vi.restoreAllMocks();
  });

  it("opens with the shown name selected and no reset while the device has its own name", async () => {
    await mountWith([device()]);

    await openRename("Galaxy Tab S9");

    expect(dialog().getAttribute("aria-labelledby")).toBeTruthy();
    expect(dialog().textContent).toContain("Rename device");
    const input = nameInput();
    expect(input.value).toBe("Galaxy Tab S9");
    expect(input.hasAttribute("maxlength")).toBe(false);
    await vi.waitFor(() => expect(document.activeElement).toBe(input));
    expect([input.selectionStart, input.selectionEnd]).toEqual([0, "Galaxy Tab S9".length]);
    expect(dialog().textContent).not.toContain("Reported as");
    expect(() => findButton("Reset name", dialog())).toThrow();
  });

  it("saves a new name, says so, and returns focus to that row's Rename button", async () => {
    await mountWith([device()]);
    sync.renameDevice.mockResolvedValue(device({ display_name: "Kitchen tablet" }));
    sync.devices.mockResolvedValue([device({ display_name: "Kitchen tablet" })]);
    await openRename("Galaxy Tab S9");

    await typeName("  Kitchen tablet ");
    await submitDialog();

    expect(sync.renameDevice).toHaveBeenCalledWith("key1", 1, "Kitchen tablet");
    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
    await vi.waitFor(() => expect(bodyText()).toContain("Device renamed"));
    expect(deviceRows()[0]?.textContent).toContain("Kitchen tablet");
    await vi.waitFor(() => expect(document.activeElement).toBe(findButton("Rename Kitchen tablet")));
  });

  it("closes without saving when the name did not change", async () => {
    await mountWith([device()]);
    await openRename("Galaxy Tab S9");

    await typeName(" Galaxy Tab S9  ");
    await submitDialog();

    expect(sync.renameDevice).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
  });

  it.each([
    ["Cancel", () => findButton("Cancel", dialog()).click()],
    [
      "Escape",
      () => document.activeElement?.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })),
    ],
  ])("returns focus to the row's Rename button after %s", async (_how, close: () => void) => {
    await mountWith([device(), device({ id: 2, device_id: "kindle", device_name: "Kindle" })]);
    await openRename("Kindle");
    await vi.waitFor(() => expect(document.activeElement).toBe(nameInput()));

    close();

    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
    await vi.waitFor(() => expect(document.activeElement).toBe(findButton("Rename Kindle")));
    expect(sync.renameDevice).not.toHaveBeenCalled();
  });

  it("shows the device it was opened for each time", async () => {
    await mountWith([device(), device({ id: 2, device_id: "kindle", device_name: "Kindle", display_name: "Reader" })]);
    await openRename("Galaxy Tab S9");
    findButton("Cancel", dialog()).click();
    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));

    await openRename("Reader");

    expect(nameInput().value).toBe("Reader");
    expect(dialog().textContent).toContain('Reported as "Kindle".');
    expect(findButton("Reset name", dialog())).toBeTruthy();
  });

  it("follows the device when the list reloads while the dialog is open", async () => {
    const { queryClient } = await mountWith([device()]);
    await openRename("Galaxy Tab S9");
    expect(() => findButton("Reset name", dialog())).toThrow();

    queryClient.setQueryData(syncKeys.devices("key1"), [device({ display_name: "Kitchen tablet" })]);
    await flushPromises();

    expect(findButton("Reset name", dialog())).toBeTruthy();
    await typeName("Galaxy Tab S9");
    sync.renameDevice.mockResolvedValue(device());
    await submitDialog();
    expect(sync.renameDevice).toHaveBeenCalledWith("key1", 1, "Galaxy Tab S9");
  });

  it("asks for a name when the field is empty and keeps focus in it", async () => {
    await mountWith([device()]);
    await openRename("Galaxy Tab S9");

    await typeName("   ");
    await submitDialog();

    expect(sync.renameDevice).not.toHaveBeenCalled();
    const input = nameInput();
    expect(input.getAttribute("aria-invalid")).toBe("true");
    const error = document.getElementById(input.getAttribute("aria-describedby")?.split(" ").at(-1) ?? "");
    expect(error?.textContent?.trim()).toBe("Enter a name");
    expect(error?.getAttribute("role")).toBe("alert");
    expect(document.activeElement).toBe(input);
    expect(isDialogOpen()).toBe(true);
  });

  it("says what the device reports itself as and can reset a given name", async () => {
    await mountWith([device({ display_name: "Kitchen tablet" })]);
    sync.renameDevice.mockResolvedValue(device());
    sync.devices.mockResolvedValue([device()]);
    await openRename("Kitchen tablet");

    expect(nameInput().value).toBe("Kitchen tablet");
    expect(dialog().textContent).toContain('Reported as "Galaxy Tab S9".');
    findButton("Reset name", dialog()).click();
    await flushPromises();

    expect(sync.renameDevice).toHaveBeenCalledWith("key1", 1, "");
    await vi.waitFor(() => expect(bodyText()).toContain("Name reset"));
    await vi.waitFor(() => expect(document.activeElement).toBe(findButton("Rename Galaxy Tab S9")));
  });

  it("resets a given name when the field is cleared", async () => {
    await mountWith([device({ display_name: "Kitchen tablet" })]);
    sync.renameDevice.mockResolvedValue(device());
    await openRename("Kitchen tablet");

    await typeName("");
    await submitDialog();

    expect(sync.renameDevice).toHaveBeenCalledWith("key1", 1, "");
  });

  it("keeps the dialog open and Save unavailable while saving", async () => {
    await mountWith([device()]);
    let finish: (renamed: SyncDevice) => void = () => {};
    sync.renameDevice.mockReturnValue(new Promise<SyncDevice>((resolve) => (finish = resolve)));
    await openRename("Galaxy Tab S9");

    await typeName("Kitchen tablet");
    await submitDialog();
    await submitDialog();

    expect(sync.renameDevice).toHaveBeenCalledTimes(1);
    expect(findButton("Save", dialog()).getAttribute("aria-disabled")).toBe("true");
    expect(findButton("Cancel", dialog()).getAttribute("aria-disabled")).toBe("true");
    findButton("Cancel", dialog()).click();
    await flushPromises();
    expect(isDialogOpen()).toBe(true);
    finish(device({ display_name: "Kitchen tablet" }));
    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
  });

  it("shows the server's reason when it rejects the name and keeps the dialog open", async () => {
    await mountWith([device()]);
    sync.renameDevice.mockRejectedValue(
      new ApiError('{"message":"name must be at most 64 characters without control characters"}', 400),
    );
    await openRename("Galaxy Tab S9");

    await typeName("Kitchen tablet");
    await submitDialog();

    await vi.waitFor(() =>
      expect(dialog().querySelector("[role='alert']")?.textContent).toContain(
        "Name must be at most 64 characters without control characters.",
      ),
    );
    expect(isDialogOpen()).toBe(true);
  });

  it("closes and says so when the device no longer exists", async () => {
    await mountWith([device(), device({ id: 2, device_id: "kindle", device_name: "Kindle" })]);
    sync.renameDevice.mockRejectedValue(new ApiError("", 404));
    sync.devices.mockResolvedValue([device()]);
    await openRename("Kindle");

    await typeName("Reader");
    await submitDialog();

    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
    await vi.waitFor(() => expect(bodyText()).toContain("Device no longer exists"));
    await vi.waitFor(() => expect(deviceRows()).toHaveLength(1));
    const heading = [...document.querySelectorAll("h3")].find((h) => h.textContent?.trim() === "Devices");
    await vi.waitFor(() => expect(document.activeElement).toBe(heading));
  });

  it("moves focus to the heading when the list drops a missing device after the dialog closed", async () => {
    await mountWith([device(), device({ id: 2, device_id: "kindle", device_name: "Kindle" })]);
    sync.renameDevice.mockRejectedValue(new ApiError("", 404));
    let reload: (devices: SyncDevice[]) => void = () => {};
    sync.devices.mockReturnValue(new Promise<SyncDevice[]>((resolve) => (reload = resolve)));
    await openRename("Kindle");
    await typeName("Reader");
    await submitDialog();
    await vi.waitFor(() => expect(document.activeElement).toBe(findButton("Rename Kindle")));

    reload([device()]);

    const heading = [...document.querySelectorAll("h3")].find((h) => h.textContent?.trim() === "Devices");
    await vi.waitFor(() => expect(document.activeElement).toBe(heading));
  });

  it("asks to try again when the rename fails for another reason", async () => {
    await mountWith([device()]);
    sync.renameDevice.mockRejectedValue(new ApiError("", 500));
    await openRename("Galaxy Tab S9");

    await typeName("Kitchen tablet");
    await submitDialog();

    await vi.waitFor(() =>
      expect(dialog().querySelector("[role='alert']")?.textContent).toContain(
        "Could not rename the device. Try again.",
      ),
    );
  });

  it("starts fresh when opened again after a failure", async () => {
    await mountWith([device()]);
    sync.renameDevice.mockRejectedValue(new ApiError("", 500));
    await openRename("Galaxy Tab S9");
    await typeName("Kitchen tablet");
    await submitDialog();
    await vi.waitFor(() => expect(dialog().querySelector("[role='alert']")).not.toBeNull());

    findButton("Cancel", dialog()).click();
    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
    await openRename("Galaxy Tab S9");

    expect(nameInput().value).toBe("Galaxy Tab S9");
    expect(dialog().querySelector("[role='alert']")).toBeNull();
  });
});
