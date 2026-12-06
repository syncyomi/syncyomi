export type LogEvent = {
  time: string;
  level: string;
  message: string;
};

export type StoredLogEvent = LogEvent & { seq: number };

export type LevelFilter = "all" | "warnings" | "errors";
