import { defineStore } from "pinia";
import { ref, shallowRef, triggerRef } from "vue";
import type { LevelFilter, LogEvent, StoredLogEvent } from "@/types/Logs";

export const MAX_LOG_LINES = 10_000;

export const useLogsStore = defineStore("logsStore", () => {
  const logs = shallowRef<StoredLogEvent[]>([]);
  let nextSeq = 0;
  const capped = ref(false);
  const scrollOnNewLog = ref(true);
  const searchFilter = ref("");
  const levelFilter = ref<LevelFilter>("all");

  const addLog = (log: LogEvent) => {
    const lines = logs.value;
    lines.push({ ...log, seq: nextSeq++ });
    if (lines.length > MAX_LOG_LINES) {
      lines.splice(0, lines.length - MAX_LOG_LINES);
      capped.value = true;
    }
    triggerRef(logs);
  };

  const clearLogs = () => {
    logs.value = [];
    capped.value = false;
  };

  return {
    logs,
    capped,
    scrollOnNewLog,
    searchFilter,
    levelFilter,
    addLog,
    clearLogs,
  };
});
