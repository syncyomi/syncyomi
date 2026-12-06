import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { bodyText, dialog, findButton, isDialogOpen, mountWithProviders } from "@/test/mountWithProviders";

const { apikeys } = vi.hoisted(() => ({ apikeys: { create: vi.fn() } }));

vi.mock("@/api/APIClient", () => ({ APIClient: { apikeys } }));

import NewKeyDialog from "./NewKeyDialog.vue";

const openDialog = async () => {
  findButton("New API key").click();
  await flushPromises();
};

const nameInput = (): HTMLInputElement => {
  const label = [...dialog().querySelectorAll("label")].find((l) => l.textContent?.trim() === "Name");
  const input = document.getElementById(label?.htmlFor ?? "");
  if (!(input instanceof HTMLInputElement)) throw new Error("Name field is not labelled");
  return input;
};

const submit = async (name: string) => {
  const input = nameInput();
  input.value = name;
  input.dispatchEvent(new Event("input"));
  await flushPromises();
  findButton("Create key", dialog()).click();
  await flushPromises();
};

describe("NewKeyDialog", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    apikeys.create.mockReset();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("asks for a name before creating a key", async () => {
    mountWithProviders(NewKeyDialog);
    await openDialog();

    await submit("   ");

    expect(apikeys.create).not.toHaveBeenCalled();
    expect(nameInput().getAttribute("aria-invalid")).toBe("true");
    const errorId = nameInput().getAttribute("aria-describedby") ?? "";
    expect(document.getElementById(errorId)?.textContent).toBe("Enter a name for the key.");
    expect(document.activeElement).toBe(nameInput());
  });

  it("leaves the name error to the field it describes instead of announcing it", async () => {
    mountWithProviders(NewKeyDialog);
    await openDialog();

    await submit("");

    expect(dialog().querySelector("[role='alert']")).toBeNull();
  });

  it("creates the key, closes and refreshes the list", async () => {
    apikeys.create.mockResolvedValue(undefined);
    const queryClient = new QueryClient();
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    mountWithProviders(NewKeyDialog, {}, queryClient);
    await openDialog();

    await submit(" tablet ");

    expect(apikeys.create).toHaveBeenCalledWith({ name: "tablet", scopes: [] });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["apiKeys"] });
    await vi.waitFor(() => expect(isDialogOpen()).toBe(false));
    await vi.waitFor(() => expect(bodyText()).toContain('API key "tablet" created'));
  });

  it("stays open and explains when the key cannot be created", async () => {
    apikeys.create.mockRejectedValue(new Error("boom"));
    mountWithProviders(NewKeyDialog);
    await openDialog();

    await submit("tablet");

    expect(isDialogOpen()).toBe(true);
    expect(dialog().querySelector("[role='alert']")?.textContent?.trim()).toBe("Could not create the key. Try again.");
  });
});
