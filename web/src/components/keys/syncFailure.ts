type FailureKind =
  | "too-large"
  | "damaged-upload"
  | "unreadable-backup"
  | "rejected-request"
  | "blocked"
  | "gateway"
  | "server-error"
  | "out-of-memory"
  | "capabilities"
  | "older-push"
  | "older-download"
  | "redirect"
  | "invalid-header"
  | "unknown";

interface FailureFix {
  readonly text: string;
  readonly code?: string;
}

export interface FailureExplanation {
  readonly kind: FailureKind;
  readonly title: string;
  readonly summary: string;
  readonly detail: string;
  readonly fix?: FailureFix;
  readonly note?: string;
  readonly nothingLost: boolean;
}

interface Device {
  readonly owner: string;
  readonly subject: string;
  readonly on: string;
  readonly from: string;
}

interface ServerAnswer {
  readonly code: number;
  readonly said: string;
}

const PAYLOAD_TOO_LARGE = "The upload is larger than the server's limit.";
const PARTS_TOO_LARGE = "A part of the library is still larger than the server's limit at 1024 parts.";
const REDIRECT = "The sync server address redirects elsewhere.";
const INVALID_HEADER = "The sync API key or the device name has a character that cannot be sent.";
const OUT_OF_MEMORY = new Set(["OutOfMemoryError", "Not enough memory to sync this library"]);
const OLDER_PUSH = "Failed to push sync data";
const OLDER_DOWNLOAD = /^Failed to download sync data:\s*([\s\S]*)$/;
const CAPABILITIES = /^Failed to probe server capabilities: (\d{3})/;
const SERVER_ANSWER = /(?:Failed to sync:|Server answered|\bHTTP) (\d{3})\b\s*([\s\S]*)$/;
const DAMAGED_UPLOAD = /gzip: invalid header|unexpected EOF|flate: corrupt input/i;
const UNREADABLE_BACKUP = /not a valid backup/i;
const GATEWAY_CODES = new Set([502, 503, 504, 520, 521, 522, 523, 524]);
const PROXY_TIMEOUT_CODE = 524;
const BLOCKED_CODES = new Set([401, 403, 404]);
const BLOCKED_HINT = "A login page, access proxy or firewall rule in front of SyncYomi can cause this.";
const PAYLOAD_TOO_LARGE_CODE = 413;
const FIRST_SERVER_ERROR = 500;
const MAX_QUOTED_LENGTH = 120;
const PROXY_NOTE = "Behind a reverse proxy? It has its own upload limit that needs raising too.";
const UPLOAD_LIMIT_SETTING = "syncMaxBodySizeMB";

const plainText = (text: string): string =>
  text
    .replace(/<[^>]*>/g, " ")
    .replace(/\s+/g, " ")
    .trim();

const shortened = (text: string): string =>
  text.length > MAX_QUOTED_LENGTH ? `${text.slice(0, MAX_QUOTED_LENGTH - 1).trimEnd()}…` : text;

const jsonMessage = (body: string): string | null => {
  try {
    const parsed: unknown = JSON.parse(body);
    if (typeof parsed === "object" && parsed !== null && "message" in parsed && typeof parsed.message === "string") {
      return parsed.message;
    }
  } catch {
    return null;
  }
  return null;
};

const serverWords = (body: string): string => shortened(jsonMessage(body.trim()) ?? plainText(body));

const parseAnswer = (message: string): ServerAnswer | null => {
  const match = SERVER_ANSWER.exec(message);
  if (!match) return null;
  return { code: Number(match[1]), said: serverWords(match[2] ?? "") };
};

const describeDevice = (name: string): Device => ({
  owner: name ? `${name}'s` : "The device's",
  subject: name || "The device",
  on: name || "the device",
  from: name ? `from ${name}` : "from the device",
});

const tooLarge = (device: Device, inParts: boolean): FailureExplanation => ({
  kind: "too-large",
  title: `${device.owner} library is too big for the upload size limit`,
  summary: "the upload was bigger than the upload size limit",
  detail: inParts
    ? "Even split into 1,024 parts, a part of the library is larger than the upload size limit."
    : "The server turned the upload away because it is larger than the upload size limit.",
  fix: {
    text: `Raise this setting in config.toml above its current value (64 unless you changed it), restart the server, then sync again on ${device.on}.`,
    code: UPLOAD_LIMIT_SETTING,
  },
  note: PROXY_NOTE,
  nothingLost: true,
});

const damagedUpload = (device: Device): FailureExplanation => ({
  kind: "damaged-upload",
  title: `The upload ${device.from} arrived incomplete`,
  summary: "the upload arrived incomplete",
  detail: "The connection dropped, or something between the app and the server changed the upload on the way.",
  fix: {
    text: `Sync again on ${device.on}. If it keeps happening behind a reverse proxy, make sure the proxy passes uploads through unchanged.`,
  },
  nothingLost: true,
});

const blockedFix = (device: Device): FailureFix => ({
  text: `Let the sync paths through without a login, check the proxy and firewall rules for them, then sync again on ${device.on}.`,
});

const gateway = (device: Device, code: number): FailureExplanation => ({
  kind: "gateway",
  title: "The reverse proxy could not reach SyncYomi",
  summary: "the reverse proxy could not reach SyncYomi",
  detail: [
    `A proxy in front of SyncYomi answered with status ${code}: it could not reach the server, or gave up waiting for it.`,
    code === PROXY_TIMEOUT_CODE ? "A large first sync can take longer than the proxy's time limit." : "",
  ]
    .filter(Boolean)
    .join(" "),
  fix: {
    text: `Check that SyncYomi is running and that the proxy points at it, then sync again on ${device.on}. A large library can need a longer proxy timeout.`,
  },
  nothingLost: false,
});

const fromAnswer = (answer: ServerAnswer, device: Device): FailureExplanation => {
  if (answer.code === PAYLOAD_TOO_LARGE_CODE) return tooLarge(device, false);
  if (GATEWAY_CODES.has(answer.code)) return gateway(device, answer.code);
  if (answer.code >= FIRST_SERVER_ERROR) {
    return {
      kind: "server-error",
      title: `The server ran into an error during the sync ${device.from}`,
      summary: "the server ran into an error",
      detail: "The server's log says what went wrong.",
      fix: { text: `Check the logs, then sync again on ${device.on}.` },
      nothingLost: false,
    };
  }
  if (BLOCKED_CODES.has(answer.code)) {
    return {
      kind: "blocked",
      title: `Something in front of SyncYomi turned away the sync ${device.from}`,
      summary: "something in front of SyncYomi turned away the sync",
      detail: `The server address answered with status ${answer.code}. ${BLOCKED_HINT}`,
      fix: blockedFix(device),
      nothingLost: true,
    };
  }
  if (UNREADABLE_BACKUP.test(answer.said)) {
    return {
      kind: "unreadable-backup",
      title: `The server could not read the upload ${device.from}`,
      summary: "the server could not read the upload",
      detail: "It turned the upload away because it is not a backup it understands.",
      fix: { text: `Update the app on ${device.on}, then sync again.` },
      nothingLost: true,
    };
  }
  return {
    kind: "rejected-request",
    title: `${device.subject} sent a request this server does not accept`,
    summary: "the app sent a request this server does not accept",
    detail: answer.said ? `The server answered: ${answer.said}` : `The server answered with status ${answer.code}.`,
    fix: { text: `Update the app on ${device.on} and this server, then sync again.` },
    nothingLost: true,
  };
};

const capabilities = (code: number, device: Device): FailureExplanation => {
  if (GATEWAY_CODES.has(code)) return gateway(device, code);
  const blocked = BLOCKED_CODES.has(code);
  return {
    kind: "capabilities",
    title: `${device.subject} could not ask the server what it supports`,
    summary: "the app could not ask the server what it supports",
    detail: `The server address answered with status ${code}.${blocked ? ` ${BLOCKED_HINT}` : ""}`,
    fix: blocked ? blockedFix(device) : { text: `Check the server address in the app on ${device.on}, then sync again.` },
    nothingLost: true,
  };
};

const fixedSentence = (reported: string, device: Device): FailureExplanation | null => {
  if (reported.startsWith(PAYLOAD_TOO_LARGE)) return tooLarge(device, false);
  if (reported.startsWith(PARTS_TOO_LARGE)) return tooLarge(device, true);
  if (reported.startsWith(REDIRECT)) {
    return {
      kind: "redirect",
      title: `The server address in the app on ${device.on} redirects elsewhere`,
      summary: "the server address in the app redirects elsewhere",
      detail: "The app does not follow redirects, so it stopped before sending anything.",
      fix: { text: "Enter the final address of the server, often the https:// one, in the app's sync settings." },
      nothingLost: true,
    };
  }
  if (reported.startsWith(INVALID_HEADER)) {
    return {
      kind: "invalid-header",
      title: `The API key or device name on ${device.on} has a character that cannot be sent`,
      summary: "the API key or device name has a character that cannot be sent",
      detail: "The app stopped before sending anything.",
      fix: { text: "Enter the API key again in the app's sync settings, and check the device name." },
      nothingLost: true,
    };
  }
  if (OUT_OF_MEMORY.has(reported)) {
    return {
      kind: "out-of-memory",
      title: `${device.subject} ran out of memory preparing the library`,
      summary: "the device ran out of memory preparing the library",
      detail: "The device did not have enough free memory to prepare the library for the upload.",
      fix: { text: `Close other apps on ${device.on} and sync again, or sync first from a device with more memory.` },
      nothingLost: false,
    };
  }
  if (reported === OLDER_PUSH) {
    return {
      kind: "older-push",
      title: `${device.subject} could not upload with the older sync method`,
      summary: "the upload with the older sync method did not go through",
      detail: "This can be a conflict with another device's upload, which sorts itself out on the next sync.",
      fix: { text: `Update the app on ${device.on} to use the newer sync method.` },
      nothingLost: false,
    };
  }
  return null;
};

const unknown = (reported: string, device: Device): FailureExplanation => {
  const quoted = shortened(plainText(reported));
  return {
    kind: "unknown",
    title: `${device.owner} last sync failed`,
    summary: quoted ? `the app reported "${quoted}"` : "the app did not say why",
    detail: quoted ? `The app reported: ${quoted}` : "The app did not say why.",
    nothingLost: false,
  };
};

export const explainFailure = (message: string, deviceName: string): FailureExplanation => {
  const reported = message.trim();
  const device = describeDevice(deviceName);

  if (DAMAGED_UPLOAD.test(reported)) return damagedUpload(device);
  const fixed = fixedSentence(reported, device);
  if (fixed) return fixed;

  const download = OLDER_DOWNLOAD.exec(reported);
  if (download) {
    const said = serverWords(download[1] ?? "");
    return {
      kind: "older-download",
      title: `${device.subject} could not download the library with the older sync method`,
      summary: "the download with the older sync method did not go through",
      detail: said ? `The server answered: ${said}` : "The server gave no reason.",
      fix: { text: `Sync again on ${device.on}. If it keeps failing, update the app to use the newer sync method.` },
      nothingLost: true,
    };
  }

  const probe = CAPABILITIES.exec(reported);
  if (probe) return capabilities(Number(probe[1]), device);

  const answer = parseAnswer(reported);
  return answer ? fromAnswer(answer, device) : unknown(reported, device);
};
