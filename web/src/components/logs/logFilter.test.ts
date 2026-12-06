import { describe, expect, it } from "vitest";
import type { LogEvent } from "@/types/Logs";
import { filterLogs, formatLogLines, levelWord, parseLine, parseTextFilter } from "./logFilter";

const line = (level: string, message: string): LogEvent => ({
  time: "2026-12-06T14:23:31Z",
  level,
  message,
});

const LINES = [
  line("DBG", "notification sent to discord"),
  line("INF", "Pixel 9 synced to phone"),
  line("WRN", "Old tablet uses the deprecated v1 sync protocol"),
  line("ERR", "Kindle sync to family rejected"),
  line("FTL", "database is gone"),
];

const messages = (lines: readonly LogEvent[]) => lines.map((l) => l.message);

describe("parseTextFilter", () => {
  it("treats empty input as no filter", () => {
    expect(parseTextFilter("  ").kind).toBe("none");
  });

  it("treats plain input as case-insensitive text", () => {
    const filter = parseTextFilter("PIXEL");

    expect(messages(filterLogs(LINES, filter, "all"))).toEqual(["Pixel 9 synced to phone"]);
  });

  it("treats /…/ input as a regular expression with optional flags", () => {
    expect(messages(filterLogs(LINES, parseTextFilter("/^(kindle|pixel)/i"), "all"))).toEqual([
      "Pixel 9 synced to phone",
      "Kindle sync to family rejected",
    ]);
  });

  it("reports an invalid regular expression instead of throwing", () => {
    const filter = parseTextFilter("/sync[/");

    expect(filter).toEqual({ kind: "invalid", reason: "Unterminated character class" });
    expect(filterLogs(LINES, filter, "all")).toHaveLength(LINES.length);
  });

  it.each(["/api/sync", "/api/v1/sync", "/healthz/readiness", "/api/sig", "/sync/gg", "/sync/x"])(
    "reads the path-like %s as plain text",
    (input) => {
      expect(parseTextFilter(input)).toEqual({ kind: "text", needle: input.toLowerCase() });
    },
  );

  it("accepts the flags that matter for matching a line", () => {
    expect(parseTextFilter("/^pixel/im").kind).toBe("regex");
  });

  it("does not treat a lone slash as a regular expression", () => {
    expect(parseTextFilter("/").kind).toBe("text");
  });
});

describe("filterLogs by level", () => {
  it("keeps warnings and anything worse for the warnings level", () => {
    expect(filterLogs(LINES, parseTextFilter(""), "warnings").map((l) => l.level)).toEqual([
      "WRN",
      "ERR",
      "FTL",
    ]);
  });

  it("keeps only errors and worse for the errors level", () => {
    expect(filterLogs(LINES, parseTextFilter(""), "errors").map((l) => l.level)).toEqual([
      "ERR",
      "FTL",
    ]);
  });
});

describe("levelWord", () => {
  it.each([
    ["TRC", "trace"],
    ["DBG", "debug"],
    ["INF", "info"],
    ["WRN", "warn"],
    ["ERR", "error"],
    ["FTL", "fatal"],
    ["PNC", "panic"],
    ["???", "???"],
  ])("names %s as %s", (level, word) => {
    expect(levelWord(level)).toBe(word);
  });
});

describe("formatLogLines", () => {
  it("writes one line per entry with time, level and message", () => {
    expect(formatLogLines([LINES[1] as LogEvent], () => "14:23:31")).toBe(
      "14:23:31 info Pixel 9 synced to phone",
    );
  });
});

describe("parseLine", () => {
  it("drops the newline the server ends every message with", () => {
    const data = JSON.stringify({ time: "2026-12-06T14:23:31Z", level: "INF", message: "Pixel 9 synced\n" });

    expect(parseLine(data)).toEqual({ time: "2026-12-06T14:23:31Z", level: "INF", message: "Pixel 9 synced" });
  });

  it("fills in a missing time or level", () => {
    expect(parseLine(JSON.stringify({ message: "hello" }))).toEqual({ time: "", level: "", message: "hello" });
  });

  it.each(["not json", "null", "42", JSON.stringify({ level: "INF" }), JSON.stringify({ message: 7 })])(
    "ignores %s",
    (data) => {
      expect(parseLine(data)).toBeNull();
    },
  );
});
