import { ApiError } from "@/api/ApiError";
import type { Notification, NotificationEvent, NotificationType } from "@/types/Notification";

export type FieldKey = "webhook" | "token" | "api_key" | "channel";
export type DraftErrors = Partial<Record<"name" | FieldKey, string>>;

export interface FieldSpec {
  readonly key: FieldKey;
  readonly label: string;
  readonly noun: string;
  readonly secret: boolean;
  readonly required: boolean;
  readonly url: boolean;
  readonly placeholder?: string;
  readonly help?: string;
}

export interface TypeDetail {
  readonly label: string;
  readonly hint: string;
  readonly fields: readonly FieldSpec[];
}

export interface Draft {
  id: number;
  enabled: boolean;
  type: NotificationType;
  name: string;
  webhook: string;
  token: string;
  api_key: string;
  channel: string;
  events: NotificationEvent[];
}

export const NOTIFICATION_TYPES = [
  "DISCORD",
  "TELEGRAM",
  "NTFY",
  "WEBHOOK",
  "NOTIFIARR",
] as const satisfies readonly NotificationType[];

export const TYPE_DETAILS = {
  DISCORD: {
    label: "Discord",
    hint: "Paste a webhook URL",
    fields: [
      {
        key: "webhook",
        label: "Webhook URL",
        noun: "webhook URL",
        secret: true,
        required: true,
        url: true,
        placeholder: "https://discord.com/api/webhooks/…",
        help: "In Discord, open the channel's settings, then Integrations, Webhooks, and copy the webhook URL.",
      },
    ],
  },
  TELEGRAM: {
    label: "Telegram",
    hint: "Bot token and channel ID",
    fields: [
      {
        key: "token",
        label: "Bot token",
        noun: "bot token",
        secret: true,
        required: true,
        url: false,
        placeholder: "1234567890:ABCdef…",
        help: "BotFather gives you this when you create the bot.",
      },
      {
        key: "channel",
        label: "Chat or channel ID",
        noun: "chat or channel ID",
        secret: false,
        required: true,
        url: false,
        placeholder: "-1001234567890",
      },
    ],
  },
  NTFY: {
    label: "ntfy",
    hint: "Paste a topic URL",
    fields: [
      {
        key: "webhook",
        label: "Topic URL",
        noun: "topic URL",
        secret: true,
        required: true,
        url: true,
        placeholder: "https://ntfy.sh/your-topic",
        help: "Anyone who knows the topic can read it, so treat it like a password.",
      },
    ],
  },
  WEBHOOK: {
    label: "Webhook",
    hint: "Any URL that accepts a POST",
    fields: [
      {
        key: "webhook",
        label: "URL",
        noun: "URL",
        secret: true,
        required: true,
        url: true,
        placeholder: "https://example.com/hooks/syncyomi",
        help: "SyncYomi sends a POST with a JSON body (event, subject, message, timestamp).",
      },
      {
        key: "token",
        label: "Bearer token (optional)",
        noun: "bearer token",
        secret: true,
        required: false,
        url: false,
        help: "Sent in the Authorization header. Leave empty if the receiver needs none.",
      },
    ],
  },
  NOTIFIARR: {
    label: "Notifiarr",
    hint: "Your Notifiarr API key",
    fields: [
      {
        key: "api_key",
        label: "API key",
        noun: "API key",
        secret: true,
        required: true,
        url: false,
        help: "Turn on the SyncYomi integration in Notifiarr and copy its API key.",
      },
    ],
  },
} satisfies Record<(typeof NOTIFICATION_TYPES)[number], TypeDetail>;

export type SupportedType = (typeof NOTIFICATION_TYPES)[number];

export const isSupportedType = (type: NotificationType): type is SupportedType =>
  NOTIFICATION_TYPES.some((supported) => supported === type);

export const typeLabel = (type: NotificationType): string =>
  isSupportedType(type) ? TYPE_DETAILS[type].label : type;

export const fieldsFor = (type: NotificationType): readonly FieldSpec[] =>
  isSupportedType(type) ? TYPE_DETAILS[type].fields : [];

export const EVENTS = [
  { value: "SYNC_STARTED", phrase: "a sync starts" },
  { value: "SYNC_SUCCESS", phrase: "a sync succeeds" },
  { value: "SYNC_FAILED", phrase: "a sync fails" },
  { value: "SYNC_ERROR", phrase: "a sync has an error" },
  { value: "SYNC_CANCELLED", phrase: "a sync is cancelled" },
  { value: "SERVER_UPDATE_AVAILABLE", phrase: "a server update is out" },
  { value: "PASSWORD_CHANGED", phrase: "the password changes" },
  { value: "PASSKEY_ADDED", phrase: "a passkey is added" },
  { value: "LOGIN_BLOCKED", phrase: "a login is blocked" },
] as const satisfies readonly { value: NotificationEvent; phrase: string }[];

export const eventPhrase = (event: NotificationEvent): string =>
  EVENTS.find((candidate) => candidate.value === event)?.phrase ?? event;

export const emptyDraft = (type: NotificationType): Draft => ({
  id: 0,
  enabled: true,
  type,
  name: "",
  webhook: "",
  token: "",
  api_key: "",
  channel: "",
  events: [],
});

export const draftFrom = (notification: Notification): Draft => ({
  id: notification.id,
  enabled: notification.enabled,
  type: notification.type,
  name: notification.name,
  webhook: notification.webhook ?? "",
  token: notification.token ?? "",
  api_key: notification.api_key ?? "",
  channel: notification.channel ?? "",
  events: [...(notification.events ?? [])],
});

export const toNotification = (draft: Draft): Notification => ({
  ...draft,
  name: draft.name.trim(),
  events: [...draft.events],
});

const URL_MESSAGE = "Enter an address that starts with http:// or https://.";

const isHttpUrl = (value: string): boolean => {
  try {
    const url = new URL(value);
    return (url.protocol === "http:" || url.protocol === "https:") && url.host !== "";
  } catch {
    return false;
  }
};

export const validateDraft = (draft: Draft): DraftErrors => {
  const errors: DraftErrors = {};
  if (!draft.name.trim()) errors.name = "Enter a name.";
  for (const field of fieldsFor(draft.type)) {
    const value = draft[field.key].trim();
    if (!value) {
      if (field.required) errors[field.key] = `Enter the ${field.noun}.`;
    } else if (field.url && !isHttpUrl(value)) {
      errors[field.key] = URL_MESSAGE;
    }
  }
  return errors;
};

const BAD_STATUS = /bad status: (\d{3})/;
const URL_REJECTED = /webhook url must|invalid webhook url/;
const UNREACHABLE = "Could not reach the destination. Check the details and try again.";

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

/** Server errors from the senders can quote the webhook URL or the whole request, so only a status code or a known validation message is ever shown. */
export const describeDeliveryError = (error: unknown): string => {
  const text = serverText(error);
  const status = BAD_STATUS.exec(text)?.[1];
  if (status) return `The destination answered with HTTP ${status}. Check the details and try again.`;
  if (URL_REJECTED.test(text)) return URL_MESSAGE;
  return UNREACHABLE;
};
