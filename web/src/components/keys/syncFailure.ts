export type FailureKind =
  | "too-large"
  | "unreadable-backup"
  | "rejected-request"
  | "damaged-upload"
  | "server-error"
  | "unknown";

export interface FailureFix {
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
  readonly lossNote: boolean;
}

const TOO_LARGE = /request body too large|backup too large|request entity too large|payload too large|content too large|\b413\b/i;
const UNREADABLE_BACKUP = /not a valid backup/i;
const REJECTED_REQUEST =
  /missing or invalid X-Device-ID|invalid X-Sync-Cursor|invalid X-Sync-Deleted-Categories|invalid X-Sync-Part|X-Sync-Part requires X-Sync-Full|outside the part declared in X-Sync-Part|invalid client-defined item/i;
const DAMAGED_UPLOAD = /gzip: invalid header|unexpected EOF|flate: corrupt input/i;
const SERVER_ERROR = /\b500\b|internal server error/i;
const SIZE = /(\d+(?:\.\d+)?)\s*(bytes|b|kib|kb|mib|mb|gib|gb)\b/gi;

const BYTES_PER_UNIT: Record<string, number> = {
  bytes: 1,
  b: 1,
  kib: 1024,
  kb: 1024,
  mib: 1024 ** 2,
  mb: 1024 ** 2,
  gib: 1024 ** 3,
  gb: 1024 ** 3,
};

const PROXY_NOTE = "Behind a reverse proxy? It has its own upload limit that needs raising too.";

const sizeMB = (value: string, unit: string): number =>
  (Number(value) * (BYTES_PER_UNIT[unit.toLowerCase()] ?? 0)) / 1024 ** 2;

const largestSizeMB = (message: string): number | null => {
  const sizes = [...message.matchAll(SIZE)].map((match) => sizeMB(match[1] ?? "", match[2] ?? ""));
  const valid = sizes.filter((size) => Number.isFinite(size) && size > 0);
  return valid.length ? Math.max(...valid) : null;
};

const formatMB = (size: number): string =>
  `${new Intl.NumberFormat("en-US", { maximumFractionDigits: size < 10 ? 1 : 0 }).format(size)} MB`;

export const suggestedUploadLimitMB = (size: number): number => {
  let limit = 1;
  while (limit <= size) limit *= 2;
  return limit;
};

const tooLarge = (message: string, owner: string, onDevice: string): FailureExplanation => {
  const size = largestSizeMB(message);
  const common = {
    kind: "too-large",
    title: `${owner} library is too big for this server's upload limit`,
    summary: "the upload was bigger than this server accepts",
    note: PROXY_NOTE,
    lossNote: true,
  } as const;
  if (size === null) {
    return {
      ...common,
      detail: "The server turned the upload away because it is larger than syncMaxBodySizeMB allows.",
      fix: {
        text: `Raise syncMaxBodySizeMB in config.toml above the size of this library's backup (the default is 64), restart the server, then sync again on ${onDevice}.`,
      },
    };
  }
  return {
    ...common,
    detail: `It tried to send ${formatMB(size)}, and the server turned it away because that is more than syncMaxBodySizeMB allows.`,
    fix: {
      text: `Raise the limit in config.toml, restart the server, then sync again on ${onDevice}.`,
      code: `syncMaxBodySizeMB = ${suggestedUploadLimitMB(size)}`,
    },
  };
};

export const explainFailure = (message: string, device: string): FailureExplanation => {
  const reported = message.trim();
  const owner = device ? `${device}'s` : "The device's";
  const fromDevice = device ? `from ${device}` : "from the device";
  const onDevice = device || "the device";

  if (TOO_LARGE.test(reported)) return tooLarge(reported, owner, onDevice);
  if (UNREADABLE_BACKUP.test(reported)) {
    return {
      kind: "unreadable-backup",
      title: `The server could not read the upload ${fromDevice}`,
      summary: "the server could not read the upload",
      detail: "It turned the upload away because it is not a backup it understands.",
      fix: { text: `Update the app on ${onDevice}, then sync again.` },
      lossNote: true,
    };
  }
  if (REJECTED_REQUEST.test(reported)) {
    return {
      kind: "rejected-request",
      title: `${device || "The device"} sent a request this server does not accept`,
      summary: "the app sent a request this server does not accept",
      detail: `The server answered: ${reported}`,
      fix: { text: `Update the app on ${onDevice} and this server, then sync again.` },
      lossNote: true,
    };
  }
  if (DAMAGED_UPLOAD.test(reported)) {
    return {
      kind: "damaged-upload",
      title: `The upload ${fromDevice} arrived incomplete`,
      summary: "the upload arrived incomplete",
      detail: "The connection dropped, or something between the app and the server changed the upload on the way.",
      fix: {
        text: `Sync again on ${onDevice}. If it keeps happening behind a reverse proxy, make sure the proxy passes uploads through unchanged.`,
      },
      lossNote: true,
    };
  }
  if (SERVER_ERROR.test(reported)) {
    return {
      kind: "server-error",
      title: `The server ran into an error during the sync ${fromDevice}`,
      summary: "the server ran into an error",
      detail: "The server's log says what went wrong.",
      fix: { text: `Check the logs, then sync again on ${onDevice}.` },
      lossNote: false,
    };
  }
  return {
    kind: "unknown",
    title: `${owner} last sync failed`,
    summary: reported ? `the app reported "${reported}"` : "the app did not say why",
    detail: reported ? `The app reported: ${reported}` : "The app did not say why.",
    lossNote: false,
  };
};
