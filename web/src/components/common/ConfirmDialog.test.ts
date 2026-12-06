import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { findButton, isDialogOpen, mountWithProviders } from "@/test/mountWithProviders";
import ConfirmDialog from "./ConfirmDialog.vue";

const mountDialog = async (pending: boolean) => {
  const onConfirm = vi.fn();
  const onUpdateOpen = vi.fn();
  mountWithProviders(ConfirmDialog, {
    open: true,
    title: "Delete Sync alerts?",
    description: "This cannot be undone.",
    confirmLabel: "Delete notification",
    pendingLabel: "Deleting…",
    pending,
    onConfirm,
    "onUpdate:open": onUpdateOpen,
  });
  await flushPromises();
  return { onConfirm, onUpdateOpen };
};

describe("ConfirmDialog", () => {
  beforeEach(() => {
    document.body.replaceChildren();
  });

  it("confirms when not pending", async () => {
    const { onConfirm } = await mountDialog(false);

    findButton("Delete notification").click();
    await flushPromises();

    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  it("keeps its buttons focusable while pending and ignores them", async () => {
    const { onConfirm, onUpdateOpen } = await mountDialog(true);
    const confirm = findButton("Deleting…");
    const cancel = findButton("Cancel");

    confirm.focus();
    confirm.click();
    cancel.click();
    await flushPromises();

    for (const button of [confirm, cancel]) {
      expect(button.disabled).toBe(false);
      expect(button.getAttribute("aria-disabled")).toBe("true");
    }
    expect(document.activeElement).toBe(confirm);
    expect(onConfirm).not.toHaveBeenCalled();
    expect(onUpdateOpen).not.toHaveBeenCalledWith(false);
    expect(isDialogOpen()).toBe(true);
  });

  it("stays open on Escape while pending", async () => {
    const { onUpdateOpen } = await mountDialog(true);

    document.activeElement?.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
    await flushPromises();

    expect(onUpdateOpen).not.toHaveBeenCalledWith(false);
    expect(isDialogOpen()).toBe(true);
  });
});
