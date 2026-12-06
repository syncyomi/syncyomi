import { formatDistanceStrict } from "date-fns";
import { countOf } from "@/utils/count";
import { STALE_SYNC_MS } from "./syncKeyModel";

export type StepState = "done" | "current" | "upcoming";

export interface ProgressStep {
  readonly label: string;
  readonly state: StepState;
}

export interface SyncWork {
  readonly series: string;
  readonly done: number;
  readonly total: number;
}

export interface ProgressSample {
  readonly at: number;
  readonly done: number;
  readonly total: number;
}

export interface EstimateState {
  readonly series: string;
  readonly first: ProgressSample;
  readonly latest: ProgressSample;
  readonly samples: number;
}

const SECOND_MS = 1_000;
const MIN_ESTIMATE_MS = 3 * SECOND_MS;
const MIN_ESTIMATE_SAMPLES = 2;
const MAX_SECONDS_LEFT = 60 * 60;
const EXACT_SECONDS = 10;
const SECONDS_STEP = 5;
const MINUTE_SECONDS = 60;
const FRESH_STATUS_MS = 2 * 60_000;
const KIB = 1024;
const BYTE_UNITS = ["B", "KB", "MB", "GB"] as const;
const FRACTION_BELOW = 10;

const STAGE_TEXT = {
  receiving: "Receiving its library",
  merging: "Merging with the library",
  sending: "Sending back what it lacks",
} as const satisfies Record<Exclude<SyncStage, "waiting">, string>;

const STEP_LABELS = ["Received from device", STAGE_TEXT.merging, STAGE_TEXT.sending] as const;

const STEP_STATES = {
  receiving: ["current", "upcoming", "upcoming"],
  merging: ["done", "current", "upcoming"],
  sending: ["done", "done", "current"],
} as const satisfies Record<Exclude<SyncStage, "waiting">, readonly StepState[]>;

const NOT_STARTED = ["upcoming", "upcoming", "upcoming"] as const;
const ALL_DONE = ["done", "done", "done"] as const;

export const secondsLeft = (state: EstimateState | undefined): number | null => {
  if (!state || state.samples < MIN_ESTIMATE_SAMPLES) return null;
  const elapsed = state.latest.at - state.first.at;
  const progressed = state.latest.done - state.first.done;
  const remaining = state.latest.total - state.latest.done;
  if (elapsed < MIN_ESTIMATE_MS || progressed <= 0 || remaining <= 0) return null;
  const seconds = Math.ceil((remaining * elapsed) / progressed / SECOND_MS);
  return Math.min(Math.max(seconds, 1), MAX_SECONDS_LEFT);
};

export const timeLeftLabel = (seconds: number): string => {
  if (seconds <= EXACT_SECONDS) return `about ${countOf(seconds, "second", "seconds")} left`;
  const rounded = Math.round(seconds / SECONDS_STEP) * SECONDS_STEP;
  if (rounded < MINUTE_SECONDS) return `about ${rounded} seconds left`;
  return `about ${countOf(Math.max(1, Math.round(seconds / MINUTE_SECONDS)), "minute", "minutes")} left`;
};

export const trackWork = (previous: EstimateState | undefined, work: SyncWork, at: number): EstimateState => {
  const sample: ProgressSample = { at, done: work.done, total: work.total };
  if (!previous || previous.series !== work.series || work.done < previous.latest.done) {
    return { series: work.series, first: sample, latest: sample, samples: 1 };
  }
  return { ...previous, latest: sample, samples: previous.samples + 1 };
};

const partsLeft = (sync: SyncProgress): boolean => sync.parts !== null && sync.parts.done < sync.parts.total;

export const syncWork = (sync: SyncProgress): SyncWork | null => {
  const { parts, bytes } = sync;
  if (parts && parts.total > 0) {
    const inFlight = bytes.expected > 0 ? Math.min(1, bytes.received / bytes.expected) : 0;
    return { series: `parts:${parts.total}`, done: Math.min(parts.done + inFlight, parts.total), total: parts.total };
  }
  if (bytes.expected > 0) return { series: `bytes:${bytes.expected}`, done: bytes.received, total: bytes.expected };
  return null;
};

export const progressPercent = (sync: SyncProgress): number | null => {
  const work = syncWork(sync);
  return work ? Math.min(100, Math.max(0, Math.round((work.done / work.total) * 100))) : null;
};

const partLabel = (parts: NonNullable<SyncProgress["parts"]>): string =>
  `part ${Math.min(parts.done + 1, parts.total)} of ${parts.total}`;

export const progressValueText = (sync: SyncProgress): string =>
  sync.parts ? partLabel(sync.parts) : `${progressPercent(sync) ?? 0}%`;

const hasReceived = (sync: SyncProgress): boolean => sync.bytes_received > 0 || (sync.parts?.done ?? 0) > 0;

const withPart = (text: string, sync: SyncProgress): string =>
  sync.parts ? `${text} · ${partLabel(sync.parts)}` : text;

export const stageLine = (sync: SyncProgress): string => {
  if (sync.stage !== "waiting") return withPart(STAGE_TEXT[sync.stage], sync);
  if (!hasReceived(sync)) return "Getting ready";
  return partsLeft(sync) ? withPart("Waiting for the next part", sync) : "Finishing up";
};

export const bytesLabel = (sync: SyncProgress): string | null => {
  const { received, expected } = sync.bytes;
  if (expected <= 0) return null;
  const unit = Math.min(Math.floor(Math.log(expected) / Math.log(KIB)), BYTE_UNITS.length - 1);
  const size = KIB ** unit;
  const digits = unit > 0 && expected / size < FRACTION_BELOW ? 1 : 0;
  const shown = received > 0 ? (received / size).toFixed(digits) : "0";
  return `${shown} of ${(expected / size).toFixed(digits)} ${BYTE_UNITS[unit]}`;
};

const stepStates = (sync: SyncProgress): readonly StepState[] => {
  if (sync.stage !== "waiting") return STEP_STATES[sync.stage];
  if (!hasReceived(sync)) return NOT_STARTED;
  return partsLeft(sync) ? STEP_STATES.receiving : ALL_DONE;
};

export const progressSteps = (sync: SyncProgress): ProgressStep[] => {
  const states = stepStates(sync);
  return STEP_LABELS.map((label, index) => ({ label, state: states[index] ?? "upcoming" }));
};

const deviceLabel = (sync: SyncProgress): string => sync.device_name || "A device";

const lowerFirst = (text: string): string => text.charAt(0).toLowerCase() + text.slice(1);

export const stageAnnouncement = (syncs: readonly SyncProgress[]): string =>
  syncs
    .flatMap((sync) =>
      sync.stage === "waiting" ? [] : [`${deviceLabel(sync)}: ${lowerFirst(STAGE_TEXT[sync.stage])}`],
    )
    .join(". ");

export const syncTitle = (sync: SyncProgress): string => `${deviceLabel(sync)} is syncing`;

export const startedLabel = (startedAt: string, now: number): string => {
  const started = Date.parse(startedAt);
  if (!Number.isFinite(started) || now - started < SECOND_MS) return "Started just now";
  return `Started ${formatDistanceStrict(started, now, { addSuffix: true })}`;
};

export const showsTimeLeft = (sync: SyncProgress): boolean =>
  sync.parts ? partsLeft(sync) : sync.stage === "receiving";

const isRunning = (status: SyncStatus | null | undefined, now: number): boolean => {
  if (status?.last_status !== "running") return false;
  const startedAt = status.last_event_at ? Date.parse(status.last_event_at) : Number.NaN;
  return !(Number.isFinite(startedAt) && now - startedAt > STALE_SYNC_MS);
};

const openSyncs = (status: SyncStatus | null | undefined, now: number): number =>
  Math.max(status?.syncing ?? 0, isRunning(status, now) ? 1 : 0);

export const shouldPollProgress = (
  status: SyncStatus | null | undefined,
  listedSyncs: number,
  now: number,
): boolean => listedSyncs > 0 || openSyncs(status, now) > 0;

export const syncingTotal = (
  statuses: readonly { status: SyncStatus | null | undefined; updatedAt: number }[],
  now: number,
): number =>
  statuses
    .filter(({ updatedAt }) => now - updatedAt < FRESH_STATUS_MS)
    .reduce((total, { status }) => total + openSyncs(status, now), 0);
