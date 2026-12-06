import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { QueryClient } from "@tanstack/vue-query";
import { bodyText, mountWithProviders } from "@/test/mountWithProviders";

const { config } = vi.hoisted(() => ({ config: { get: vi.fn(), update: vi.fn() } }));

vi.mock("@/api/APIClient", () => ({ APIClient: { config } }));

import LogLevelSetting from "./LogLevelSetting.vue";

const levelSelect = (): HTMLSelectElement => {
  const label = [...document.querySelectorAll("label")].find(
    (l) => l.textContent?.trim() === "Detail level",
  );
  const select = document.getElementById(label?.htmlFor ?? "");
  if (!(select instanceof HTMLSelectElement)) throw new Error("Detail level is not labelled");
  return select;
};

const choose = async (value: string) => {
  levelSelect().value = value;
  levelSelect().dispatchEvent(new Event("change"));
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

    expect(levelSelect().value).toBe("INFO");
    expect([...levelSelect().options].map((option) => option.value)).toEqual([
      "TRACE",
      "DEBUG",
      "INFO",
      "WARN",
      "ERROR",
    ]);
  });

  it("saves a new level and says so", async () => {
    config.update.mockResolvedValue(undefined);
    const queryClient = new QueryClient();
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    await mountSetting(queryClient);

    await choose("DEBUG");

    expect(config.update).toHaveBeenCalledWith({ log_level: "DEBUG" });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["config"] });
    await vi.waitFor(() => expect(bodyText()).toContain("Log level set to Debug"));
  });

  it("stays focusable but ignores changes while a change is saving", async () => {
    config.update.mockReturnValue(new Promise(() => {}));
    await mountSetting();

    await choose("DEBUG");
    expect(levelSelect().getAttribute("aria-disabled")).toBe("true");
    expect(levelSelect().disabled).toBe(false);
    await choose("ERROR");

    expect(config.update).toHaveBeenCalledTimes(1);
    expect(levelSelect().value).toBe("DEBUG");
  });

  it("says so when the current level cannot be loaded", async () => {
    config.get.mockRejectedValueOnce(new Error("offline"));
    config.get.mockResolvedValueOnce({ log_level: "WARN" });
    await mountSetting();
    expect(bodyText()).toContain("Could not load the current level.");

    [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "Try again")?.click();
    await flushPromises();

    expect(levelSelect().value).toBe("WARN");
  });

  it("goes back to the saved level when the change fails", async () => {
    config.update.mockRejectedValue(new Error("boom"));
    await mountSetting();

    await choose("ERROR");

    await vi.waitFor(() =>
      expect(bodyText()).toContain("Could not change the log level. Try again."),
    );
    expect(levelSelect().value).toBe("INFO");
  });
});
