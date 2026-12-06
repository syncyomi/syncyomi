import { ApiError } from "@/api/ApiError";

const BAD_STATUS = /bad status: (\d{3})/;
const URL_REJECTED = /webhook url must|invalid webhook url/;
const URL_MESSAGE = "Enter an address that starts with http:// or https://.";
const UNREACHABLE = "Could not reach the notification service. Check the details and try again.";

const serverText = (error: unknown): string => {
  if (!(error instanceof ApiError)) return "";
  try {
    const parsed: unknown = JSON.parse(error.message);
    if (typeof parsed === "object" && parsed !== null && "message" in parsed) {
      return typeof parsed.message === "string" ? parsed.message : "";
    }
  } catch {
    return error.message;
  }
  return "";
};

export const describeDeliveryError = (error: unknown): string => {
  const text = serverText(error);
  const status = BAD_STATUS.exec(text)?.[1];
  if (status) {
    return `The notification service answered with HTTP ${status}. Check the details and try again.`;
  }
  if (URL_REJECTED.test(text)) return URL_MESSAGE;
  return UNREACHABLE;
};
