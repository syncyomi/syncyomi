<template>
  <section :aria-labelledby="titleId">
    <Card class="gap-3 p-4">
      <div class="flex min-w-0 flex-col gap-0.5">
        <h3 :id="titleId" class="text-base font-semibold break-words">{{ syncTitle(sync) }}</h3>
        <p class="text-sm text-muted-foreground">{{ startedLabel(sync.started_at, now) }}</p>
      </div>

      <div class="flex flex-col gap-1">
        <p class="break-words">{{ stageLine(sync) }}</p>
        <p v-if="detail" class="text-sm text-muted-foreground tabular-nums">{{ detail }}</p>
      </div>

      <Progress
        v-if="percent !== null"
        :get-value-label="() => PROGRESS_NAME"
        :get-value-text="() => progressValueText(sync)"
        :model-value="percent"
      />

      <ol aria-label="Sync steps" class="flex flex-col gap-x-6 gap-y-1.5 text-sm md:flex-row md:flex-wrap">
        <li
          v-for="step in steps"
          :key="step.label"
          :aria-current="step.state === 'current' ? 'step' : undefined"
          :class="cn('flex items-center gap-2', step.state === 'upcoming' && 'text-muted-foreground')"
        >
          <CheckIcon
            v-if="step.state === 'done'"
            aria-hidden="true"
            class="size-4 shrink-0 text-callout-good-foreground"
          />
          <Spinner
            v-else-if="step.state === 'current'"
            aria-hidden="true"
            class="shrink-0 motion-reduce:animate-none"
            role="presentation"
          />
          <CircleIcon v-else aria-hidden="true" class="size-4 shrink-0" />
          <span :class="cn(step.state === 'current' && 'font-medium')">
            {{ step.label }}<span class="sr-only">, {{ STEP_STATE_TEXT[step.state] }}</span>
          </span>
        </li>
      </ol>
    </Card>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { CheckIcon, CircleIcon } from "@lucide/vue";
import { cn } from "@/lib/utils";
import { Card } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { Spinner } from "@/components/ui/spinner";
import {
  bytesLabel,
  progressPercent,
  progressSteps,
  progressValueText,
  showsTimeLeft,
  stageLine,
  startedLabel,
  syncTitle,
  timeLeftLabel,
  type StepState,
} from "./syncProgressModel";

const PROGRESS_NAME = "Sync progress";

const STEP_STATE_TEXT = {
  done: "done",
  current: "in progress",
  upcoming: "not started",
} as const satisfies Record<StepState, string>;

const props = defineProps<{ sync: SyncProgress; secondsLeft: number | null; now: number }>();

const titleId = useId();
const percent = computed(() => progressPercent(props.sync));
const steps = computed(() => progressSteps(props.sync));
const detail = computed(() => {
  const timeLeft =
    props.secondsLeft !== null && showsTimeLeft(props.sync) ? timeLeftLabel(props.secondsLeft) : null;
  return [bytesLabel(props.sync), timeLeft].filter((part) => part !== null).join(" · ");
});
</script>
