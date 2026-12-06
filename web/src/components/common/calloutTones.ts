type CalloutTone = "attention" | "good";

interface CalloutClasses {
  readonly box: string;
  readonly heading: string;
  readonly divider: string;
}

export const CALLOUT_TONES = {
  attention: {
    box: "border border-callout-attention-border bg-callout-attention text-callout-attention-foreground",
    heading: "text-callout-attention-heading",
    divider: "border-callout-attention-border",
  },
  good: {
    box: "border border-callout-good-border bg-callout-good text-callout-good-foreground",
    heading: "text-callout-good-heading",
    divider: "border-callout-good-border",
  },
} as const satisfies Record<CalloutTone, CalloutClasses>;
