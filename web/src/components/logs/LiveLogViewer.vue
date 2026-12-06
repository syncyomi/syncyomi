<template>
  <div class="flex flex-col gap-3">
    <div class="flex flex-wrap items-end gap-3">
      <div class="flex min-w-0 flex-[1_1_260px] flex-col gap-1.5">
        <Label for="log-filter">Filter</Label>
        <Input
          id="log-filter"
          v-model="store.searchFilter"
          :aria-describedby="textFilter.kind === 'invalid' ? filterErrorId : undefined"
          :aria-invalid="textFilter.kind === 'invalid' ? 'true' : undefined"
          autocomplete="off"
          class="h-11"
          placeholder="Text or /regex/"
          spellcheck="false"
        />
      </div>
      <fieldset class="flex flex-col gap-1.5">
        <legend class="sr-only">Level</legend>
        <div class="flex overflow-hidden rounded-md border border-input">
          <label v-for="option in LEVEL_OPTIONS" :key="option.value" class="border-input not-first:border-l">
            <input
              v-model="store.levelFilter"
              class="peer sr-only"
              :name="levelGroupName"
              type="radio"
              :value="option.value"
            />
            <span
              class="flex min-h-11 cursor-pointer items-center px-3.5 text-sm font-medium text-muted-foreground transition-colors duration-150 peer-checked:bg-accent peer-checked:font-semibold peer-checked:text-accent-foreground peer-focus-visible:outline-2 peer-focus-visible:-outline-offset-2 peer-focus-visible:outline-ring hover:text-foreground"
            >
              {{ option.label }}
            </span>
          </label>
        </div>
      </fieldset>
      <Button
        :aria-pressed="store.scrollOnNewLog"
        class="min-h-11 px-3.5"
        type="button"
        variant="outline"
        @click="toggleFollowing"
      >
        <span
          aria-hidden="true"
          :class="
            store.scrollOnNewLog
              ? 'bg-green-500 dark:bg-green-400'
              : 'border border-muted-foreground bg-transparent'
          "
          class="size-2 rounded-full"
        />
        Following live
      </Button>
      <CopyButton label="Copy visible" subject="log lines" :value="visibleText" />
      <Button class="min-h-11 px-3.5" type="button" variant="ghost" @click="store.clearLogs()">
        Clear
      </Button>
    </div>

    <p v-if="textFilter.kind === 'invalid'" :id="filterErrorId" class="text-sm text-destructive">
      That is not a valid regular expression: {{ textFilter.reason }}
    </p>

    <p class="text-[13px] text-muted-foreground">{{ countText }}</p>

    <div
      ref="viewport"
      aria-label="Server log"
      aria-live="off"
      class="h-[60vh] min-h-64 overflow-auto rounded-lg border border-border bg-sidebar py-2 font-mono text-[13px]"
      role="log"
      tabindex="0"
      @scroll="onScroll"
    >
      <p v-if="visibleLines.length === 0" class="px-4 py-2 font-sans text-sm text-muted-foreground">
        {{ emptyText }}
      </p>
      <div v-else class="relative min-w-full" :style="{ height: `${virtualizer.getTotalSize()}px` }">
        <div
          v-for="row in virtualizer.getVirtualItems()"
          :key="row.key.toString()"
          :class="ROW_TONES[levelSeverity(lineAt(row.index).level)]"
          class="absolute top-0 left-0 flex w-max min-w-full gap-4 px-4 leading-6 whitespace-pre"
          data-log-line
          :style="{ height: `${ROW_HEIGHT}px`, transform: `translateY(${row.start}px)` }"
        >
          <span class="text-muted-foreground">{{ formatTime(lineAt(row.index).time) }}</span>
          <span
            :class="LEVEL_TONES[levelSeverity(lineAt(row.index).level)]"
            class="w-11 shrink-0"
          >{{ levelWord(lineAt(row.index).level) }}</span>
          <span data-log-message>{{ lineAt(row.index).message }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script lang="ts" setup>
import { computed, nextTick, onBeforeUnmount, onMounted, useId, useTemplateRef, watch } from "vue";
import { useVirtualizer } from "@tanstack/vue-virtual";
import { format, isValid } from "date-fns";
import { APIClient } from "@/api/APIClient";
import { useLogsStore } from "@/store/logStore";
import type { LogEvent } from "@/types/Logs";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import CopyButton from "@/components/common/CopyButton.vue";
import {
  filterLogs,
  formatLogLines,
  levelSeverity,
  levelWord,
  parseTextFilter,
  type LevelFilter,
} from "./logFilter";

const ROW_HEIGHT = 24;
const BOTTOM_SLACK = ROW_HEIGHT * 2;
const NUMBER_FORMAT = new Intl.NumberFormat("en-US");

const LEVEL_OPTIONS: readonly { value: LevelFilter; label: string }[] = [
  { value: "all", label: "All" },
  { value: "warnings", label: "Warnings" },
  { value: "errors", label: "Errors" },
];

const ROW_TONES = {
  error: "bg-red-50 text-red-900 dark:bg-[#2A1212] dark:text-red-200",
  warning: "bg-amber-50 text-amber-900 dark:bg-[#1C1708] dark:text-amber-100",
  normal: "",
} satisfies Record<ReturnType<typeof levelSeverity>, string>;

const LEVEL_TONES = {
  error: "font-semibold text-red-700 dark:text-red-300",
  warning: "font-semibold text-amber-700 dark:text-amber-300",
  normal: "text-blue-700 dark:text-blue-300",
} satisfies Record<ReturnType<typeof levelSeverity>, string>;

const store = useLogsStore();
const viewport = useTemplateRef<HTMLElement>("viewport");
const filterErrorId = useId();
const levelGroupName = useId();

const textFilter = computed(() => parseTextFilter(store.searchFilter));
const visibleLines = computed(() => filterLogs(store.logs, textFilter.value, store.levelFilter));

const virtualizer = useVirtualizer(
  computed(() => ({
    count: visibleLines.value.length,
    getScrollElement: () => viewport.value,
    estimateSize: () => ROW_HEIGHT,
    overscan: 12,
  })),
);

const lineAt = (index: number): LogEvent =>
  visibleLines.value[index] ?? { time: "", level: "", message: "" };

const formatTime = (time: string): string => {
  const date = new Date(time);
  return isValid(date) ? format(date, "HH:mm:ss") : "--:--:--";
};

const visibleText = (): string => formatLogLines(visibleLines.value, formatTime);

const countText = computed(() => {
  const total = NUMBER_FORMAT.format(store.logs.length);
  const shown = NUMBER_FORMAT.format(visibleLines.value.length);
  return shown === total ? `${total} lines` : `Showing ${shown} of ${total} lines`;
});

const emptyText = computed(() =>
  store.logs.length === 0 ? "Waiting for new log lines…" : "No lines match the filters.",
);

const scrollToNewest = async () => {
  await nextTick();
  const count = visibleLines.value.length;
  if (count > 0) virtualizer.value.scrollToIndex(count - 1, { align: "end" });
};

const toggleFollowing = () => {
  store.scrollOnNewLog = !store.scrollOnNewLog;
  if (store.scrollOnNewLog) void scrollToNewest();
};

const onScroll = () => {
  const element = viewport.value;
  if (!element || !store.scrollOnNewLog) return;
  const atBottom = element.scrollTop + element.clientHeight >= element.scrollHeight - BOTTOM_SLACK;
  if (!atBottom) store.scrollOnNewLog = false;
};

watch(
  () => visibleLines.value.length,
  () => {
    if (store.scrollOnNewLog) void scrollToNewest();
  },
);

const parseLine = (data: string): LogEvent | null => {
  try {
    const parsed: unknown = JSON.parse(data);
    if (typeof parsed !== "object" || parsed === null) return null;
    const { time, level, message } = parsed as Record<string, unknown>;
    if (typeof message !== "string") return null;
    return {
      time: typeof time === "string" ? time : "",
      level: typeof level === "string" ? level : "",
      message,
    };
  } catch {
    return null;
  }
};

let source: EventSource | undefined;

onMounted(() => {
  store.clearLogs();
  source = APIClient.events.logs();
  source.onmessage = (event: MessageEvent<string>) => {
    const entry = parseLine(event.data);
    if (entry) store.addLog(entry);
  };
});

onBeforeUnmount(() => source?.close());
</script>
