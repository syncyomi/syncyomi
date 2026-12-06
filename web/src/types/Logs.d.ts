export type LogEvent = {
  time: string;
  level: string;
  message: string;
};

export type LevelFilter = "all" | "warnings" | "errors";
