import { describe, expect, it } from "vitest";
import { ApiError } from "@/api/ApiError";
import { describeDeliveryError } from "./deliveryError";

const SECRET_URL = "https://discord.com/api/webhooks/123/very-secret-token";

const apiError = (message: string) => new ApiError(JSON.stringify({ message }), 500);

describe("describeDeliveryError", () => {
  it("reports only the status code the destination answered with", () => {
    const message = describeDeliveryError(apiError(`bad status: 404 body: {"url":"${SECRET_URL}"}`));

    expect(message).toBe("The notification service answered with HTTP 404. Check the details and try again.");
  });

  it("never repeats the server's text, which can contain the address", () => {
    const message = describeDeliveryError(apiError(`could not make request to ${SECRET_URL}`));

    expect(message).not.toContain("secret");
    expect(message).toBe("Could not reach the notification service. Check the details and try again.");
  });

  it("explains a rejected address in plain words", () => {
    expect(describeDeliveryError(apiError("webhook url must start with http:// or https://"))).toBe(
      "Enter an address that starts with http:// or https://.",
    );
  });

  it("handles errors that are not from the API", () => {
    expect(describeDeliveryError(new Error("offline"))).toBe(
      "Could not reach the notification service. Check the details and try again.",
    );
  });
});
