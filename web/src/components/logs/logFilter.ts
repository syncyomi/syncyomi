import type { LevelFilter, LogEvent } from "@/types/Logs";
export type TextFilter =
  | { kind: "none" }
  | { kind: "text"; needle: string }
  | { kind: "regex"; pattern: RegExp }
  | { kind: "invalid"; reason: string };

const REGEX_INPUT = /^\/(.+)\/([a-z]*)$/;
const MATCHING_FLAGS: ReadonlySet<string> = new Set(["i", "m", "s", "u", "v"]);
/** V8 prefixes regex errors with the whole pattern, which the filter field already shows. */
const ENGINE_PREFIX = /^Invalid regular expression: \/.*\/[a-z]*: /;

const LEVEL_WORDS: Readonly<Record<string, string>> = {
  TRC: "trace",
  DBG: "debug",
  INF: "info",
  WRN: "warn",
  ERR: "error",
  FTL: "fatal",
  PNC: "panic",
};

const ERROR_LEVELS: ReadonlySet<string> = new Set(["ERR", "FTL", "PNC"]);
const WARNING_LEVELS: ReadonlySet<string> = new Set(["WRN", ...ERROR_LEVELS]);

const hasOnlyMatchingFlags = (flags: string): boolean =>
  [...flags].every((flag) => MATCHING_FLAGS.has(flag)) && new Set(flags).size === flags.length;

export const parseTextFilter = (input: string): TextFilter => {
  const trimmed = input.trim();
  if (!trimmed) return { kind: "none" };
  const regex = REGEX_INPUT.exec(trimmed);
  if (!regex || !hasOnlyMatchingFlags(regex[2] ?? "")) {
    return { kind: "text", needle: trimmed.toLowerCase() };
  }
  try {
    return { kind: "regex", pattern: new RegExp(regex[1] ?? "", regex[2]) };
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    return { kind: "invalid", reason: message.replace(ENGINE_PREFIX, "") };
  }
};

const matchesText = (message: string, text: TextFilter): boolean => {
  switch (text.kind) {
    case "none":
    case "invalid":
      return true;
    case "text":
      return message.toLowerCase().includes(text.needle);
    case "regex":
      text.pattern.lastIndex = 0;
      return text.pattern.test(message);
  }
};

const matchesLevel = (level: string, filter: LevelFilter): boolean => {
  switch (filter) {
    case "all":
      return true;
    case "warnings":
      return WARNING_LEVELS.has(level);
    case "errors":
      return ERROR_LEVELS.has(level);
  }
};

export const filterLogs = <Line extends LogEvent>(
  lines: readonly Line[],
  text: TextFilter,
  level: LevelFilter,
): Line[] => lines.filter((line) => matchesLevel(line.level, level) && matchesText(line.message, text));

export const levelWord = (level: string): string => LEVEL_WORDS[level] ?? level.toLowerCase();

export const levelSeverity = (level: string): "error" | "warning" | "normal" => {
  if (ERROR_LEVELS.has(level)) return "error";
  return WARNING_LEVELS.has(level) ? "warning" : "normal";
};

export const formatLogLines = (
  lines: readonly LogEvent[],
  formatTime: (time: string) => string,
): string =>
  lines.map((line) => `${formatTime(line.time)} ${levelWord(line.level)} ${line.message}`).join("\n");

const textField = (value: object, key: string): string | undefined => {
  if (!(key in value)) return undefined;
  const field: unknown = Reflect.get(value, key);
  return typeof field === "string" ? field : undefined;
};

export const parseLine = (data: string): LogEvent | null => {
  let parsed: unknown;
  try {
    parsed = JSON.parse(data);
  } catch {
    return null;
  }
  if (typeof parsed !== "object" || parsed === null) return null;
  const message = textField(parsed, "message");
  if (message === undefined) return null;
  return {
    time: textField(parsed, "time") ?? "",
    level: textField(parsed, "level") ?? "",
    message: message.replace(/\r?\n$/, ""),
  };
};
