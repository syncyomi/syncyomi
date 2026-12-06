export type PillTone = "good" | "active" | "attention" | "neutral";

export const PILL_TONES = {
  good: "bg-green-100 text-green-800 dark:bg-[#0F2A1A] dark:text-green-300",
  active: "bg-blue-100 text-blue-800 dark:bg-blue-950 dark:text-blue-300",
  attention: "bg-amber-100 text-amber-900 dark:bg-[#2A1F08] dark:text-amber-300",
  neutral: "bg-secondary text-secondary-foreground",
} as const satisfies Record<PillTone, string>;
