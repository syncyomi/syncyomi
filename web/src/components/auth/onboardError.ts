import { ApiError } from "@/api/ApiError";
import {
  FORBIDDEN,
  SERVER_ERROR,
  SERVICE_UNAVAILABLE,
  serverMessage,
} from "./apiErrorMessage";

export const ONBOARD_FAILED_MESSAGE =
  "Could not create the account. One may already exist, or this browser still has an old session: clear this site's cookies and try again.";
export const ONBOARD_UNAVAILABLE_MESSAGE =
  "Could not create the account right now. Try again shortly.";

export function onboardErrorMessage(error: unknown): string {
  if (!(error instanceof ApiError)) return ONBOARD_UNAVAILABLE_MESSAGE;

  if (error.status >= SERVER_ERROR && error.status !== SERVICE_UNAVAILABLE) {
    return ONBOARD_UNAVAILABLE_MESSAGE;
  }
  if (error.status === FORBIDDEN) return ONBOARD_FAILED_MESSAGE;

  return serverMessage(error) || ONBOARD_UNAVAILABLE_MESSAGE;
}
