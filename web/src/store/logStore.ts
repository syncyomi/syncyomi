import { defineStore } from "pinia";
import { ref } from "vue";
import type { LogEvent } from "@/types/Logs";
import type { LevelFilter } from "@/components/logs/logFilter";

export const useLogsStore = defineStore("logsStore", () => {
  const logs = ref<LogEvent[]>([]);
  const scrollOnNewLog = ref(true);
  const searchFilter = ref("");
  const levelFilter = ref<LevelFilter>("all");

  const addLog = (log: LogEvent) => {
    logs.value.push(log);
  };

  const clearLogs = () => {
    logs.value = [];
  };

  return {
    logs,
    scrollOnNewLog,
    searchFilter,
    levelFilter,
    addLog,
    clearLogs,
  };
});
