import { ApiError } from "@/api/ApiError";
import { deviceName } from "./syncKeyModel";

export const MAX_NAME_LENGTH = 64;

const BAD_REQUEST = 400;
const CONTROL_CHARACTER = /\p{Cc}/u;
const RETRY_MESSAGE = "Could not rename the device. Try again.";

export type RenameStep =
  | { readonly kind: "unchanged" }
  | { readonly kind: "invalid"; readonly message: string }
  | { readonly kind: "save"; readonly name: string };

export const renameStep = (device: SyncDevice, input: string): RenameStep => {
  const name = input.trim();
  if (name === deviceName(device)) return { kind: "unchanged" };
  if (!name) return device.display_name ? { kind: "save", name } : { kind: "invalid", message: "Enter a name" };
  if (CONTROL_CHARACTER.test(name)) return { kind: "invalid", message: "Remove tabs and other control characters" };
  if ([...name].length > MAX_NAME_LENGTH) return { kind: "invalid", message: `Use at most ${MAX_NAME_LENGTH} characters` };
  return { kind: "save", name };
};

const jsonMessage = (body: string): string | null => {
  try {
    const parsed: unknown = JSON.parse(body);
    return typeof parsed === "object" && parsed !== null && "message" in parsed && typeof parsed.message === "string"
      ? parsed.message
      : null;
  } catch {
    return null;
  }
};

const asSentence = (text: string): string => {
  const trimmed = text.trim().replace(/\.$/, "");
  return trimmed ? `${trimmed.charAt(0).toUpperCase()}${trimmed.slice(1)}.` : "";
};

export const renameError = (error: unknown): string => {
  if (!(error instanceof ApiError) || error.status !== BAD_REQUEST) return RETRY_MESSAGE;
  const body = error.message.trim();
  if (body.includes("<")) return RETRY_MESSAGE;
  return asSentence(jsonMessage(body) ?? body) || RETRY_MESSAGE;
};
