import { describe, expect, it } from "vitest";
import {
  NOTIFICATION_TYPES,
  sentenceCase,
  toNotification,
  TYPE_DETAILS,
  emptyDraft,
  eventPhrase,
  validateDraft,
} from "./notificationModel";

describe("notification types", () => {
  it("offers only the types the server can send", () => {
    expect(NOTIFICATION_TYPES).toEqual(["DISCORD", "TELEGRAM", "NTFY", "WEBHOOK", "NOTIFIARR"]);
  });

  it("asks Telegram for a bot token and a chat ID only", () => {
    expect(TYPE_DETAILS.TELEGRAM.fields.map((field) => field.key)).toEqual(["token", "channel"]);
  });
});

describe("validateDraft", () => {
  it("names each missing required field", () => {
    const errors = validateDraft(emptyDraft("WEBHOOK"));

    expect(errors).toEqual({
      name: "Enter a name.",
      webhook: "Enter the URL.",
      events: "Choose at least one event",
    });
  });

  it("rejects an address that is not http or https", () => {
    const draft = { ...emptyDraft("DISCORD"), name: "Alerts", webhook: "ftp://example.com/hook", events: ["SYNC_FAILED" as const] };

    expect(validateDraft(draft)).toEqual({
      webhook: "Enter an address that starts with http:// or https://.",
    });
  });

  it("accepts a complete draft and leaves optional fields empty", () => {
    const draft = { ...emptyDraft("WEBHOOK"), name: "Hook", webhook: "http://127.0.0.1:9000/hook", events: ["SYNC_FAILED" as const] };

    expect(validateDraft(draft)).toEqual({});
  });

  it("does not require a URL for a channel ID", () => {
    const draft = { ...emptyDraft("TELEGRAM"), name: "Bot", token: "123:abc", channel: "-100200", events: ["SYNC_FAILED" as const] };

    expect(validateDraft(draft)).toEqual({});
  });
});

describe("eventPhrase", () => {
  it("describes an event as the end of a sentence", () => {
    expect(eventPhrase("SYNC_FAILED")).toBe("a sync fails");
    expect(eventPhrase("LOGIN_BLOCKED")).toBe("a login is blocked");
  });
});

describe("toNotification", () => {
  it("trims the name and every address or secret", () => {
    const draft = {
      ...emptyDraft("WEBHOOK"),
      name: " Hook ",
      webhook: " http://127.0.0.1:9000/hook ",
      token: " t0ken ",
      events: ["SYNC_FAILED" as const],
    };

    expect(toNotification(draft)).toEqual(
      expect.objectContaining({ name: "Hook", webhook: "http://127.0.0.1:9000/hook", token: "t0ken" }),
    );
  });
});

describe("sentenceCase", () => {
  it("capitalises the first letter of a phrase", () => {
    expect(sentenceCase("a sync fails")).toBe("A sync fails");
  });
});
