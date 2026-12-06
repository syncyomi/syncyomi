import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { reactive } from "vue";
import { QueryClient } from "@tanstack/vue-query";
import { ApiError } from "@/api/ApiError";
import type { Notification } from "@/types/Notification";
import { bodyText, dialog, findButton, isDialogOpen, mountWithProviders } from "@/test/mountWithProviders";

const { notifications } = vi.hoisted(() => ({
  notifications: { create: vi.fn(), update: vi.fn(), delete: vi.fn(), test: vi.fn() },
}));

vi.mock("@/api/APIClient", () => ({ APIClient: { notifications } }));

import NotificationDialog from "./NotificationDialog.vue";

const SECRET_URL = "http://127.0.0.1:9000/very-secret-hook";

const mountDialog = async (extra: Record<string, unknown> = {}, queryClient = new QueryClient()) => {
  const props = reactive({
    open: true,
    "onUpdate:open": vi.fn((next: boolean) => {
      props.open = next;
    }),
    ...extra,
  });
  const mounted = mountWithProviders(NotificationDialog, props, queryClient);
  await flushPromises();
  return { ...mounted, props };
};

const field = (label: string): HTMLInputElement => {
  const element = [...dialog().querySelectorAll("label")].find(
    (candidate) => candidate.textContent?.trim() === label,
  );
  const input = document.getElementById(element?.htmlFor ?? "");
  if (!(input instanceof HTMLInputElement)) throw new Error(`No field labelled ${label}`);
  return input;
};

const fill = async (label: string, value: string) => {
  const input = field(label);
  input.value = value;
  input.dispatchEvent(new Event("input"));
  await flushPromises();
};

const checkbox = (label: string): HTMLElement => {
  const element = [...dialog().querySelectorAll("label")].find(
    (candidate) => candidate.textContent?.trim() === label,
  );
  const box = document.getElementById(element?.htmlFor ?? "");
  if (box?.getAttribute("role") !== "checkbox") throw new Error(`No checkbox ${label}`);
  return box;
};

const check = async (label: string) => {
  checkbox(label).click();
  await flushPromises();
};

const QUIET_LABEL = "Deliver routine syncs quietly";

const accessibleName = (element: Element): string => {
  const labelledBy = element.getAttribute("aria-labelledby");
  if (labelledBy) return document.getElementById(labelledBy)?.textContent?.trim() ?? "";
  const label = element.getAttribute("aria-label") ?? dialog().querySelector(`label[for="${element.id}"]`)?.textContent;
  return (label ?? "").trim();
};

const quietSwitch = (): HTMLElement => {
  const found = [...dialog().querySelectorAll<HTMLElement>("[role='switch']")].find(
    (candidate) => accessibleName(candidate) === QUIET_LABEL,
  );
  if (!found) throw new Error(`No switch named ${QUIET_LABEL}`);
  return found;
};

const errorFor = (label: string): string => {
  const id = field(label).getAttribute("aria-describedby") ?? "";
  return id
    .split(" ")
    .map((part) => document.getElementById(part)?.textContent?.trim() ?? "")
    .join(" ");
};

const saved: Notification = {
  id: 7,
  name: "Sync alerts",
  enabled: true,
  type: "DISCORD",
  events: ["SYNC_FAILED"],
  webhook: "https://discord.com/api/webhooks/1/secret",
  token: "",
  api_key: "",
  channel: "",
};

describe("NotificationDialog", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    Object.values(notifications).forEach((mock) => mock.mockReset());
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("starts with the type picker and then asks only for that type's fields", async () => {
    await mountDialog();
    expect(dialog().textContent).toContain("Choose a service.");

    findButton(/^Telegram/, dialog()).click();
    await flushPromises();

    expect(document.activeElement).toBe(field("Name"));
    expect(field("Bot token")).toBeTruthy();
    expect(field("Chat or channel ID")).toBeTruthy();
    expect(dialog().textContent).not.toContain("Webhook URL");
  });

  it("names each missing field next to it and moves focus to the first", async () => {
    await mountDialog({ type: "WEBHOOK" });

    findButton("Save", dialog()).click();
    await flushPromises();

    expect(notifications.create).not.toHaveBeenCalled();
    expect(field("Name").getAttribute("aria-invalid")).toBe("true");
    expect(errorFor("Name")).toContain("Enter a name.");
    expect(errorFor("URL")).toContain("Enter the URL.");
    expect(document.activeElement).toBe(field("Name"));
    expect(dialog().textContent).toContain("Choose at least one event.");
  });

  it("asks for at least one event next to the event list", async () => {
    await mountDialog({ type: "DISCORD" });
    await fill("Name", "Alerts");
    await fill("Webhook URL", "https://discord.com/api/webhooks/1/abc");

    findButton("Save", dialog()).click();
    await flushPromises();

    expect(notifications.create).not.toHaveBeenCalled();
    const events = dialog().querySelector("fieldset");
    expect(events?.getAttribute("aria-describedby")).toBeTruthy();
    const errorId = events?.getAttribute("aria-describedby") ?? "";
    expect(document.getElementById(errorId)?.textContent).toContain("Choose at least one event.");
    expect(document.activeElement).toBe(events?.querySelector("[role='checkbox']"));
  });

  it("checks and clears every event from All events", async () => {
    await mountDialog({ type: "DISCORD" });
    expect(checkbox("All events").getAttribute("aria-checked")).toBe("false");

    await check("A sync fails");
    expect(checkbox("All events").getAttribute("aria-checked")).toBe("mixed");

    await check("All events");
    expect(checkbox("All events").getAttribute("aria-checked")).toBe("true");
    expect(checkbox("A sync starts").getAttribute("aria-checked")).toBe("true");
    expect(checkbox("A login is blocked").getAttribute("aria-checked")).toBe("true");

    await check("All events");
    expect(checkbox("A sync fails").getAttribute("aria-checked")).toBe("false");
    expect(checkbox("All events").getAttribute("aria-checked")).toBe("false");
  });

  it("checks the range between two events on a shift click", async () => {
    await mountDialog({ type: "DISCORD" });
    await check("A sync succeeds");

    checkbox("A sync is cancelled").dispatchEvent(new MouseEvent("click", { bubbles: true, shiftKey: true }));
    await flushPromises();

    expect(checkbox("A sync starts").getAttribute("aria-checked")).toBe("false");
    expect(checkbox("A sync succeeds").getAttribute("aria-checked")).toBe("true");
    expect(checkbox("A sync fails").getAttribute("aria-checked")).toBe("true");
    expect(checkbox("A sync has an error").getAttribute("aria-checked")).toBe("true");
    expect(checkbox("A sync is cancelled").getAttribute("aria-checked")).toBe("true");
    expect(checkbox("A server update is available").getAttribute("aria-checked")).toBe("false");

    checkbox("A sync fails").dispatchEvent(new MouseEvent("click", { bubbles: true, shiftKey: true }));
    await flushPromises();

    expect(checkbox("A sync succeeds").getAttribute("aria-checked")).toBe("true");
    expect(checkbox("A sync fails").getAttribute("aria-checked")).toBe("false");
    expect(checkbox("A sync has an error").getAttribute("aria-checked")).toBe("false");
    expect(checkbox("A sync is cancelled").getAttribute("aria-checked")).toBe("false");
  });

  it("goes back to the first type when the type is changed", async () => {
    await mountDialog({ type: "DISCORD" });

    findButton("Change type", dialog()).click();
    await flushPromises();

    expect(document.activeElement).toBe(findButton(/^Discord/, dialog()));
  });

  it("keeps Save focusable but ignores it while saving", async () => {
    notifications.create.mockReturnValue(new Promise(() => {}));
    await mountDialog({ type: "WEBHOOK" });
    await fill("Name", "Local hook");
    await fill("URL", SECRET_URL);
    await check("A sync fails");
    const save = findButton("Save", dialog());

    save.click();
    await flushPromises();
    expect(save.getAttribute("aria-disabled")).toBe("true");
    expect(save.disabled).toBe(false);
    save.click();
    await flushPromises();

    expect(notifications.create).toHaveBeenCalledTimes(1);
  });

  it("keeps password managers from filling the secrets", async () => {
    await mountDialog({ type: "WEBHOOK" });

    expect(field("URL").getAttribute("autocomplete")).toBe("new-password");
    expect(field("Bearer token (optional)").getAttribute("autocomplete")).toBe("new-password");
  });

  it("rejects an address that is not http or https", async () => {
    await mountDialog({ type: "DISCORD" });
    await fill("Name", "Alerts");
    await fill("Webhook URL", "ftp://example.com/hook");

    findButton("Save", dialog()).click();
    await flushPromises();

    expect(errorFor("Webhook URL")).toContain("Enter a URL that starts with http:// or https://.");
  });

  it("hides secrets until revealed", async () => {
    await mountDialog({ type: "WEBHOOK" });
    expect(field("URL").type).toBe("password");
    expect(field("Bearer token (optional)").type).toBe("password");

    findButton("Show URL", dialog()).click();
    await flushPromises();

    expect(field("URL").type).toBe("text");
    expect(findButton("Hide URL", dialog())).toBeTruthy();
  });

  it("creates a destination with the chosen events", async () => {
    notifications.create.mockResolvedValue(undefined);
    const queryClient = new QueryClient();
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    const { props } = await mountDialog({ type: "WEBHOOK" }, queryClient);
    await fill("Name", "Local hook");
    await fill("URL", `${SECRET_URL} `);
    await fill("Bearer token (optional)", " t0ken ");
    await check("A sync fails");

    findButton("Save", dialog()).click();
    await flushPromises();

    expect(notifications.create).toHaveBeenCalledWith(
      expect.objectContaining({
        name: "Local hook",
        type: "WEBHOOK",
        enabled: true,
        webhook: SECRET_URL,
        token: "t0ken",
        events: ["SYNC_FAILED"],
      }),
    );
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["notifications"] });
    expect(props.open).toBe(false);
    await vi.waitFor(() => expect(bodyText()).toContain("Local hook saved"));
  });

  it("sends a test with the values in the form before saving", async () => {
    notifications.test.mockResolvedValue(undefined);
    await mountDialog({ type: "WEBHOOK" });
    await fill("Name", "Local hook");
    await fill("URL", SECRET_URL);
    await check("A sync fails");

    findButton("Send test", dialog()).click();
    await flushPromises();

    expect(notifications.test).toHaveBeenCalledWith(
      expect.objectContaining({ name: "Local hook", webhook: SECRET_URL }),
    );
    expect(notifications.create).not.toHaveBeenCalled();
    expect(isDialogOpen()).toBe(true);
    await vi.waitFor(() => expect(bodyText()).toContain("Test sent to Local hook"));
  });

  it("keeps the address out of a failure message", async () => {
    notifications.create.mockRejectedValue(
      new ApiError(JSON.stringify({ message: `could not make request to ${SECRET_URL}` }), 500),
    );
    await mountDialog({ type: "WEBHOOK" });
    await fill("Name", "Local hook");
    await fill("URL", SECRET_URL);
    await check("A sync fails");

    findButton("Save", dialog()).click();
    await flushPromises();

    const alert = dialog().querySelector("[role='alert']");
    expect(alert?.textContent).toContain("Could not save Local hook.");
    expect(bodyText()).not.toContain("very-secret-hook");
    expect(isDialogOpen()).toBe(true);
  });

  it("edits a saved destination in place", async () => {
    notifications.update.mockResolvedValue(undefined);
    await mountDialog({ notification: saved });
    expect(field("Name").value).toBe("Sync alerts");
    expect(field("Webhook URL").value).toBe(saved.webhook);

    await fill("Name", "Failures");
    findButton("Save", dialog()).click();
    await flushPromises();

    expect(notifications.update).toHaveBeenCalledWith(
      expect.objectContaining({ id: 7, name: "Failures", webhook: saved.webhook, events: ["SYNC_FAILED"] }),
    );
  });

  it("shows the saved events as checked and saves the events left checked", async () => {
    notifications.update.mockResolvedValue(undefined);
    await mountDialog({ notification: saved });
    expect(checkbox("A sync fails").getAttribute("aria-checked")).toBe("true");
    expect(checkbox("A sync has an error").getAttribute("aria-checked")).toBe("false");

    await check("A sync fails");
    await check("A sync has an error");
    expect(checkbox("A sync fails").getAttribute("aria-checked")).toBe("false");
    findButton("Save", dialog()).click();
    await flushPromises();

    expect(notifications.update).toHaveBeenCalledWith(
      expect.objectContaining({ id: 7, events: ["SYNC_ERROR"] }),
    );
  });

  it("offers quiet delivery of routine syncs, off at first", async () => {
    notifications.create.mockResolvedValue(undefined);
    await mountDialog({ type: "WEBHOOK" });
    await fill("Name", "Local hook");
    await fill("URL", SECRET_URL);
    await check("A sync succeeds");

    expect(quietSwitch().getAttribute("aria-checked")).toBe("false");
    const description = document.getElementById(quietSwitch().getAttribute("aria-describedby") ?? "");
    expect(description?.textContent?.trim()).toBe("Started, completed and cancelled syncs make no sound.");

    findButton("Save", dialog()).click();
    await flushPromises();

    expect(notifications.create).toHaveBeenCalledWith(expect.objectContaining({ quiet_routine: false }));
  });

  it("saves quiet delivery when it is switched on", async () => {
    notifications.create.mockResolvedValue(undefined);
    await mountDialog({ type: "WEBHOOK" });
    await fill("Name", "Local hook");
    await fill("URL", SECRET_URL);
    await check("A sync succeeds");

    quietSwitch().click();
    await flushPromises();
    expect(quietSwitch().getAttribute("aria-checked")).toBe("true");
    findButton("Save", dialog()).click();
    await flushPromises();

    expect(notifications.create).toHaveBeenCalledWith(expect.objectContaining({ quiet_routine: true }));
  });

  it("shows a saved quiet delivery as on and can switch it off", async () => {
    notifications.update.mockResolvedValue(undefined);
    await mountDialog({ notification: { ...saved, quiet_routine: true } });
    expect(quietSwitch().getAttribute("aria-checked")).toBe("true");

    quietSwitch().click();
    await flushPromises();
    findButton("Save", dialog()).click();
    await flushPromises();

    expect(notifications.update).toHaveBeenCalledWith(expect.objectContaining({ id: 7, quiet_routine: false }));
  });

  it("deletes a saved destination after confirmation", async () => {
    notifications.delete.mockResolvedValue(undefined);
    const { props } = await mountDialog({ notification: saved });

    findButton("Delete", dialog()).click();
    await flushPromises();
    const confirm = document.querySelector<HTMLElement>("[role='alertdialog']");
    expect(confirm?.textContent).toContain("Delete Sync alerts?");
    findButton("Delete notification", confirm ?? document.body).click();
    await flushPromises();

    expect(notifications.delete).toHaveBeenCalledWith(7);
    expect(props.open).toBe(false);
    await vi.waitFor(() => expect(bodyText()).toContain("Sync alerts deleted"));
  });
});
