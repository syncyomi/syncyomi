import { beforeEach, describe, expect, it } from "vitest";
import { createPinia, setActivePinia } from "pinia";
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
});
