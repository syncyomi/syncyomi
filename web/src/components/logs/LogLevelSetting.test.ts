import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { bodyText, mountWithProviders } from "@/test/mountWithProviders";

const { config } = vi.hoisted(() => ({ config: { get: vi.fn(), update: vi.fn() } }));

vi.mock("@/api/APIClient", () => ({ APIClient: { config } }));

import LogLevelSetting from "./LogLevelSetting.vue";

const levelTrigger = (): HTMLButtonElement => {
  const label = [...document.querySelectorAll("label")].find(
    (l) => l.textContent?.trim() === "Detail level",
  );
  const trigger = document.getElementById(label?.htmlFor ?? "");
  if (!(trigger instanceof HTMLButtonElement) || trigger.getAttribute("role") !== "combobox") {
    throw new Error("Detail level is not a labelled combobox");
  }
  return trigger;
};

const shownLevel = (): string => levelTrigger().textContent?.trim() ?? "";

const options = (): HTMLElement[] => [...document.querySelectorAll<HTMLElement>("[role='option']")];

const pressOnTrigger = async (key: string) => {
  levelTrigger().focus();
  levelTrigger().dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
  await flushPromises();
};

const choose = async (name: string) => {
  await pressOnTrigger("Enter");
  options()
    .find((option) => option.textContent?.trim() === name)
    ?.click();
  await flushPromises();
};

const mountSetting = async (queryClient = new QueryClient()) => {
  const mounted = mountWithProviders(LogLevelSetting, {}, queryClient);
  await flushPromises();
  return mounted;
};

describe("LogLevelSetting", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    config.get.mockReset();
    config.update.mockReset();
    config.get.mockResolvedValue({ log_level: "INFO" });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows the server's level among the levels it accepts", async () => {
    await mountSetting();

    expect(shownLevel()).toBe("Info");
    await pressOnTrigger("Enter");
    expect(options().map((option) => option.textContent?.trim())).toEqual([
      "Trace (everything)",
      "Debug (more detail)",
      "Info",
      "Warnings and errors",
      "Errors only",
    ]);
    expect(options().find((option) => option.getAttribute("aria-selected") === "true")?.textContent?.trim()).toBe(
      "Info",
    );
  });

  it("describes the level with the hint under it", async () => {
    await mountSetting();

    const hint = document.getElementById(levelTrigger().getAttribute("aria-describedby") ?? "");

    expect(hint?.textContent).toContain("The choice is saved to config.toml.");
  });

  it("saves a new level and says so", async () => {
    config.update.mockResolvedValue(undefined);
    const queryClient = new QueryClient();
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    await mountSetting(queryClient);

    await choose("Debug (more detail)");

    expect(config.update).toHaveBeenCalledWith({ log_level: "DEBUG" });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["config"] });
    expect(shownLevel()).toBe("Debug (more detail)");
    await vi.waitFor(() => expect(bodyText()).toContain("Log level set to Debug"));
  });

  it("does not save the level that is already set", async () => {
    await mountSetting();

    await choose("Info");

    expect(config.update).not.toHaveBeenCalled();
    expect(shownLevel()).toBe("Info");
  });

  it("stays focused but ignores changes while a change is saving", async () => {
    config.update.mockReturnValue(new Promise(() => {}));
    await mountSetting();

    await choose("Debug (more detail)");
    expect(levelTrigger().getAttribute("aria-disabled")).toBe("true");
    expect(levelTrigger().disabled).toBe(false);
    await vi.waitFor(() => expect(document.activeElement).toBe(levelTrigger()));
    await pressOnTrigger("Enter");
    expect(options()).toEqual([]);
    await pressOnTrigger("E");

    expect(config.update).toHaveBeenCalledTimes(1);
    expect(shownLevel()).toBe("Debug (more detail)");
  });

  it("says so when the current level cannot be loaded", async () => {
    config.get.mockRejectedValueOnce(new Error("offline"));
    config.get.mockResolvedValueOnce({ log_level: "WARN" });
    await mountSetting();
    expect(bodyText()).toContain("Could not load the current level.");

    [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "Try again")?.click();
    await flushPromises();

    expect(shownLevel()).toBe("Warnings and errors");
  });

  it("goes back to the saved level when the change fails", async () => {
    config.update.mockRejectedValue(new Error("boom"));
    await mountSetting();

    await choose("Errors only");

    await vi.waitFor(() =>
      expect(bodyText()).toContain("Could not change the log level. Try again."),
    );
    expect(shownLevel()).toBe("Info");
  });
});
