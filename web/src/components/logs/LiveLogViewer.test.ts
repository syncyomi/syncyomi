import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import type { LogEvent } from "@/types/Logs";
import { createPinia } from "pinia";
import { bodyText, findButton, mountWithProviders } from "@/test/mountWithProviders";

const stream = vi.hoisted(() => ({
  source: null as null | { onmessage: ((event: { data: string }) => void) | null; close: () => void },
  opened: 0,
}));

vi.mock("@/api/APIClient", () => ({
  APIClient: {
    events: {
      logs: () => {
        stream.opened += 1;
        stream.source = { onmessage: null, close: vi.fn() };
        return stream.source;
      },
    },
  },
}));

import LiveLogViewer from "./LiveLogViewer.vue";

const line = (level: string, message: string): LogEvent => ({
  time: "2026-12-06T14:23:31Z",
  level,
  message: `${message}\n`,
});

const send = async (...lines: LogEvent[]) => {
  for (const entry of lines) stream.source?.onmessage?.({ data: JSON.stringify(entry) });
  await flushPromises();
};

const logRegion = (): HTMLElement => {
  const region = document.querySelector<HTMLElement>("[role='log']");
  if (!region) throw new Error("No log region");
  return region;
};

const renderedMessages = (): string[] =>
  [...logRegion().querySelectorAll("[data-log-line]")].map(
    (row) => row.querySelector("[data-log-message]")?.textContent ?? "",
  );

const filterInput = (): HTMLInputElement => {
  const input = document.querySelector<HTMLInputElement>("input#log-filter");
  if (!input) throw new Error("No filter input");
  return input;
};

const typeFilter = async (value: string) => {
  filterInput().value = value;
  filterInput().dispatchEvent(new Event("input"));
  await flushPromises();
};

const levelGroup = (): HTMLElement => {
  const group = document.querySelector<HTMLElement>("[role='group'][aria-label='Level']");
  if (!group) throw new Error("No level group");
  return group;
};

const levelButton = (label: string): HTMLButtonElement => findButton(label, levelGroup());

const chooseLevel = async (label: string) => {
  levelButton(label).click();
  await flushPromises();
};

const followToggle = (): HTMLButtonElement => findButton("Follow live");

const labelledControl = (label: string): HTMLElement => {
  const element = [...document.querySelectorAll("label")].find(
    (candidate) => candidate.textContent?.trim() === label,
  );
  const control = document.getElementById(element?.htmlFor ?? "");
  if (!control) throw new Error(`No control labelled ${label}`);
  return control;
};

const mountViewer = async (pinia = createPinia()) => {
  const mounted = mountWithProviders(LiveLogViewer, {}, undefined, pinia);
  await flushPromises();
  return mounted;
};

const VIEWPORT_HEIGHT = 480;
const ROW_HEIGHT = 24;

const fitScrollHeightToRows = (region: HTMLElement) => {
  Object.defineProperty(region, "scrollHeight", {
    configurable: true,
    get: () => parseFloat(region.querySelector<HTMLElement>(":scope > div")?.style.height ?? "0"),
  });
};
const clientHeight = Object.getOwnPropertyDescriptor(HTMLElement.prototype, "clientHeight");

describe("LiveLogViewer", () => {
  beforeEach(() => {
    Object.defineProperty(HTMLElement.prototype, "clientHeight", {
      configurable: true,
      get: () => VIEWPORT_HEIGHT,
    });
    document.body.replaceChildren();
    stream.source = null;
    stream.opened = 0;
  });

  afterEach(() => {
    if (clientHeight) Object.defineProperty(HTMLElement.prototype, "clientHeight", clientHeight);
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("shows streamed lines with their level as text in a quiet log region", async () => {
    await mountViewer();

    await send(line("INF", "Pixel 9 synced to phone"), line("ERR", "Kindle sync rejected"));

    expect(stream.opened).toBe(1);
    expect(renderedMessages()).toEqual(["Pixel 9 synced to phone", "Kindle sync rejected"]);
    expect(logRegion().getAttribute("aria-live")).toBe("off");
    expect(logRegion().textContent).toContain("info");
    expect(logRegion().textContent).toContain("error");
  });

  it("ignores a line that is not valid JSON", async () => {
    await mountViewer();

    stream.source?.onmessage?.({ data: "not json" });
    await send(line("INF", "still running"));

    expect(renderedMessages()).toEqual(["still running"]);
  });

  it("filters by text and by /regex/", async () => {
    await mountViewer();
    await send(line("INF", "Pixel 9 synced"), line("INF", "Kindle synced"), line("DBG", "noise"));

    await typeFilter("kindle");
    expect(renderedMessages()).toEqual(["Kindle synced"]);

    await typeFilter("/^(pixel|kindle)/i");
    expect(renderedMessages()).toEqual(["Pixel 9 synced", "Kindle synced"]);
  });

  it("explains an invalid regex next to the filter without hiding lines", async () => {
    await mountViewer();
    await send(line("INF", "Pixel 9 synced"));

    await typeFilter("/sync[/");

    expect(filterInput().getAttribute("aria-invalid")).toBe("true");
    const errorId = filterInput().getAttribute("aria-describedby") ?? "";
    const message = document.getElementById(errorId);
    expect(message?.textContent).toContain("not a valid regular expression");
    expect(message?.closest("[role='status']")).not.toBeNull();
    expect(renderedMessages()).toEqual(["Pixel 9 synced"]);
  });

  it("narrows to warnings or errors", async () => {
    await mountViewer();
    await send(line("INF", "a"), line("WRN", "b"), line("ERR", "c"));

    await chooseLevel("Warnings");
    expect(renderedMessages()).toEqual(["b", "c"]);

    await chooseLevel("Errors");
    expect(renderedMessages()).toEqual(["c"]);
  });

  it("names the level group and marks only the chosen level as pressed", async () => {
    await mountViewer();

    await chooseLevel("Warnings");

    expect(levelButton("All").getAttribute("aria-pressed")).toBe("false");
    expect(levelButton("Warnings").getAttribute("aria-pressed")).toBe("true");
    expect(levelButton("Errors").getAttribute("aria-pressed")).toBe("false");
  });

  it("keeps a level chosen when the pressed one is pressed again", async () => {
    await mountViewer();
    await send(line("INF", "a"), line("ERR", "c"));
    await chooseLevel("Errors");

    await chooseLevel("Errors");

    expect(levelButton("Errors").getAttribute("aria-pressed")).toBe("true");
    expect(renderedMessages()).toEqual(["c"]);
  });

  it("renders only a window of rows when there are thousands of lines", async () => {
    await mountViewer();

    await send(...Array.from({ length: 5_000 }, (_, i) => line("INF", `line ${i}`)));

    expect(renderedMessages().length).toBeGreaterThan(0);
    expect(renderedMessages().length).toBeLessThan(200);
    expect(bodyText()).toContain("5,000 lines");
  });

  it("stops following when scrolled up and resumes at the end from the button", async () => {
    await mountViewer();
    await send(line("INF", "a"));
    const follow = followToggle();
    expect(follow.getAttribute("aria-pressed")).toBe("true");
    const region = logRegion();
    Object.defineProperty(region, "scrollHeight", { configurable: true, value: 10_000 });
    Object.defineProperty(region, "clientHeight", { configurable: true, value: 400 });
    region.scrollTop = 1_000;

    region.dispatchEvent(new Event("scroll"));
    await flushPromises();
    expect(follow.getAttribute("aria-pressed")).toBe("false");

    const scrollTo = vi.spyOn(region, "scrollTo");
    follow.click();
    await flushPromises();
    expect(follow.getAttribute("aria-pressed")).toBe("true");
    expect(scrollTo).toHaveBeenCalled();
  });

  it("copies the lines that match the filters", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
    await mountViewer();
    await send(line("INF", "keep me"), line("DBG", "drop me"));
    await typeFilter("keep");

    findButton(/^Copy visible/).click();
    await flushPromises();

    expect(writeText).toHaveBeenCalledTimes(1);
    const copied = String(writeText.mock.calls[0]?.[0]);
    expect(copied).toMatch(/^\d{2}:\d{2}:\d{2} info keep me$/);
    expect(copied).not.toContain("drop me");
    await vi.waitFor(() =>
      expect(bodyText()).toContain("Copied. Lines are copied as shown, nothing is hidden."),
    );
  });

  it("clears the lines on request", async () => {
    await mountViewer();
    await send(line("INF", "a"));

    findButton("Clear").click();
    await flushPromises();

    expect(renderedMessages()).toEqual([]);
    expect(bodyText()).toContain("Waiting for new log lines");
  });

  it("keeps a status region ready for the pattern error before there is one", async () => {
    await mountViewer();

    const status = document.querySelector("[data-filter-status]");
    expect(status?.getAttribute("role")).toBe("status");
    expect(status?.textContent?.trim()).toBe("");
  });

  it("describes the log region with the line count", async () => {
    await mountViewer();
    await send(line("INF", "a"), line("INF", "b"));

    const countId = logRegion().getAttribute("aria-describedby") ?? "";
    expect(document.getElementById(countId)?.textContent).toContain("2 lines");
  });

  it("says when older lines were dropped", async () => {
    await mountViewer();

    await send(...Array.from({ length: 10_001 }, (_, i) => line("INF", `line ${i}`)));

    expect(bodyText()).toContain("Showing the last 10,000 lines");
  });

  it("keeps the lines being read still while paused as the oldest lines are dropped", async () => {
    await mountViewer();
    await send(...Array.from({ length: 10_000 }, (_, i) => line("INF", `line ${i}`)));
    const region = logRegion();
    fitScrollHeightToRows(region);
    region.scrollTop = 120_000;
    region.dispatchEvent(new Event("scroll"));
    await flushPromises();
    expect(followToggle().getAttribute("aria-pressed")).toBe("false");
    const firstRowBefore = renderedMessages()[0];

    await send(...Array.from({ length: 10 }, (_, i) => line("INF", `new ${i}`)));

    expect(renderedMessages()[0]).toBe(firstRowBefore);
    expect(region.scrollTop).toBe(120_000 - 10 * ROW_HEIGHT);
  });

  it("scrolls to the newest line when following and the log is full", async () => {
    await mountViewer();
    labelledControl("Wrap long lines").click();
    await flushPromises();
    await send(...Array.from({ length: 10_000 }, (_, i) => line("INF", `line ${i}`)));
    const region = logRegion();
    fitScrollHeightToRows(region);
    region.scrollTop = region.scrollHeight - VIEWPORT_HEIGHT;
    region.dispatchEvent(new Event("scroll"));
    await flushPromises();
    const scrollTo = vi.spyOn(region, "scrollTo");

    await send(line("INF", "newest"));

    expect(followToggle().getAttribute("aria-pressed")).toBe("true");
    expect(scrollTo.mock.lastCall?.[0]).toEqual(
      expect.objectContaining({ top: region.scrollHeight - VIEWPORT_HEIGHT }),
    );
    expect(renderedMessages().at(-1)).toBe("newest");
  });

  it("follows live again each time the page opens", async () => {
    const pinia = createPinia();
    const first = await mountViewer(pinia);
    await send(line("INF", "a"));
    const region = logRegion();
    Object.defineProperty(region, "scrollHeight", { configurable: true, value: 10_000 });
    region.scrollTop = 1_000;
    region.dispatchEvent(new Event("scroll"));
    await flushPromises();
    expect(followToggle().getAttribute("aria-pressed")).toBe("false");
    first.wrapper.unmount();

    await mountViewer(pinia);

    expect(followToggle().getAttribute("aria-pressed")).toBe("true");
  });

  it("keeps the follow toggle's name the same whether it is on or off", async () => {
    await mountViewer();
    const follow = followToggle();
    expect(follow.hasAttribute("aria-label")).toBe(false);
    expect(follow.textContent?.trim()).toBe("Follow live");

    follow.click();
    await flushPromises();

    expect(follow.getAttribute("aria-pressed")).toBe("false");
    expect(follow.textContent?.trim()).toBe("Follow live");
  });

  it("wraps long lines unless asked not to, and lets rows grow", async () => {
    await mountViewer();
    await send(line("INF", "x".repeat(400)));
    const wrap = labelledControl("Wrap long lines");
    expect(wrap.getAttribute("role")).toBe("checkbox");
    expect(wrap.getAttribute("aria-checked")).toBe("true");
    const row = logRegion().querySelector<HTMLElement>("[data-log-line]");
    expect(row?.className).toContain("whitespace-pre-wrap");
    expect(row?.style.height).toBe("");
    expect(row?.hasAttribute("data-index")).toBe(true);

    wrap.click();
    await flushPromises();

    expect(wrap.getAttribute("aria-checked")).toBe("false");
    expect(logRegion().querySelector<HTMLElement>("[data-log-line]")?.style.height).toBe("24px");
  });

  it("closes the stream when it leaves the page", async () => {
    const { wrapper } = await mountViewer();
    const source = stream.source;

    wrapper.unmount();

    expect(source?.close).toHaveBeenCalled();
  });
});
