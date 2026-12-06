import { beforeEach, describe, expect, it } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { computed, isReactive } from "vue";
import { useLogsStore } from "./logStore";
import type { LogEvent } from "@/types/Logs";

const logEvent = (message: string): LogEvent => ({ time: "", level: "INF", message });

describe("logsStore", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it("addLog appends to logs", () => {
    const store = useLogsStore();
    store.addLog(logEvent("first"));
    store.addLog(logEvent("second"));

    expect(store.logs).toHaveLength(2);
    expect(store.logs[1]?.message).toBe("second");
  });

  it("clearLogs empties the logs", () => {
    const store = useLogsStore();
    store.addLog(logEvent("first"));

    store.clearLogs();

    expect(store.logs).toHaveLength(0);
  });

  it("follows new lines and shows every level until told otherwise", () => {
    const store = useLogsStore();

    expect(store.scrollOnNewLog).toBe(true);
    expect(store.levelFilter).toBe("all");
    expect(store.searchFilter).toBe("");
  });

  it("keeps only the newest 10,000 lines and says it dropped some", () => {
    const store = useLogsStore();
    const count = computed(() => store.logs.length);

    for (let i = 0; i < 10_005; i++) store.addLog(logEvent(`line ${i}`));

    expect(count.value).toBe(10_000);
    expect(store.logs[0]?.message).toBe("line 5");
    expect(store.capped).toBe(true);
  });

  it("numbers each line in arrival order, past the cap and after a clear", () => {
    const store = useLogsStore();
    for (let i = 0; i < 10_002; i++) store.addLog(logEvent(`line ${i}`));
    const beforeClear = store.logs.map((line) => line.seq);

    store.clearLogs();
    store.addLog(logEvent("after clear"));

    expect(beforeClear[0]).toBe(2);
    expect(beforeClear.at(-1)).toBe(10_001);
    expect(beforeClear.every((seq, i) => i === 0 || seq === (beforeClear[i - 1] ?? 0) + 1)).toBe(true);
    expect(store.logs[0]?.seq).toBe(10_002);
  });

  it("does not make every line deeply reactive", () => {
    const store = useLogsStore();
    store.addLog(logEvent("first"));

    expect(isReactive(store.logs[0])).toBe(false);
  });

  it("forgets the cap once cleared", () => {
    const store = useLogsStore();
    for (let i = 0; i < 10_001; i++) store.addLog(logEvent(`line ${i}`));

    store.clearLogs();

    expect(store.capped).toBe(false);
  });
});
