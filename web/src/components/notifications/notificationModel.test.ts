import { describe, expect, it } from "vitest";
import { ApiError } from "@/api/ApiError";
import {
  NOTIFICATION_TYPES,
  TYPE_DETAILS,
  describeDeliveryError,
  emptyDraft,
  eventPhrase,
  validateDraft,
} from "./notificationModel";

const SECRET_URL = "https://discord.com/api/webhooks/123/very-secret-token";

const apiError = (message: string) =>
  new ApiError(JSON.stringify({ message }), 500);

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

    expect(errors).toEqual({ name: "Enter a name.", webhook: "Enter the URL." });
  });

  it("rejects an address that is not http or https", () => {
    const draft = { ...emptyDraft("DISCORD"), name: "Alerts", webhook: "ftp://example.com/hook" };

    expect(validateDraft(draft)).toEqual({
      webhook: "Enter an address that starts with http:// or https://.",
    });
  });

  it("accepts a complete draft and leaves optional fields empty", () => {
    const draft = { ...emptyDraft("WEBHOOK"), name: "Hook", webhook: "http://127.0.0.1:9000/hook" };

    expect(validateDraft(draft)).toEqual({});
  });

  it("does not require a URL for a channel ID", () => {
    const draft = { ...emptyDraft("TELEGRAM"), name: "Bot", token: "123:abc", channel: "-100200" };

    expect(validateDraft(draft)).toEqual({});
  });
});

describe("describeDeliveryError", () => {
  it("reports only the status code the destination answered with", () => {
    const message = describeDeliveryError(apiError(`bad status: 404 body: {"url":"${SECRET_URL}"}`));

    expect(message).toBe("The destination answered with HTTP 404. Check the details and try again.");
  });

  it("never repeats the server's text, which can contain the address", () => {
    const message = describeDeliveryError(apiError(`could not make request to ${SECRET_URL}`));

    expect(message).not.toContain("secret");
    expect(message).toBe("Could not reach the destination. Check the details and try again.");
  });

  it("explains a rejected address in plain words", () => {
    expect(describeDeliveryError(apiError("webhook url must start with http:// or https://"))).toBe(
      "Enter an address that starts with http:// or https://.",
    );
  });

  it("handles errors that are not from the API", () => {
    expect(describeDeliveryError(new Error("offline"))).toBe(
      "Could not reach the destination. Check the details and try again.",
    );
  });
});

describe("eventPhrase", () => {
  it("describes an event as the end of a sentence", () => {
    expect(eventPhrase("SYNC_FAILED")).toBe("a sync fails");
    expect(eventPhrase("LOGIN_BLOCKED")).toBe("a login is blocked");
  });
});
