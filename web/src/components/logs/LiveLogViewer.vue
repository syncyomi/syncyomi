<template>
  <div class="flex flex-col gap-3">
    <div class="flex flex-wrap items-end gap-3">
      <div class="flex min-w-0 flex-[1_1_260px] flex-col gap-1.5">
        <Label for="log-filter">Filter</Label>
        <Input
          id="log-filter"
          v-model="store.searchFilter"
          :aria-describedby="filterErrorId"
          :aria-invalid="textFilter.kind === 'invalid' ? 'true' : undefined"
          autocomplete="off"
          class="h-11"
          placeholder="Text or /regex/"
          spellcheck="false"
        />
      </div>
      <SegmentedControl v-model="store.levelFilter" legend="Level" :options="LEVEL_OPTIONS" />
      <Button class="min-h-11 px-3.5" type="button" variant="outline" @click="toggleFollowing">
        <span
          aria-hidden="true"
          :class="
            store.scrollOnNewLog
              ? 'bg-green-500 dark:bg-green-400'
              : 'border border-muted-foreground bg-transparent'
          "
          class="size-2 rounded-full"
        />
        {{ store.scrollOnNewLog ? "Following live" : "Paused, follow live" }}
      </Button>
      <CopyButton
        label="Copy visible"
        plural
        subject="log lines"
        success-message="Copied. Lines are copied as shown, nothing is hidden."
        :value="visibleText"
      />
      <label class="flex min-h-11 cursor-pointer items-center gap-2 text-sm">
        <input v-model="wrapLines" class="size-4 accent-primary" type="checkbox" />
        Wrap long lines
      </label>
      <Button class="min-h-11 px-3.5" type="button" variant="ghost" @click="store.clearLogs()">
        Clear
      </Button>
    </div>

    <p :id="filterErrorId" class="text-sm text-destructive" data-filter-status role="status">
      <template v-if="textFilter.kind === 'invalid'">
        That is not a valid regular expression: {{ textFilter.reason }}
      </template>
    </p>

    <p :id="countId" class="text-[13px] text-muted-foreground">{{ countText }}</p>

    <div
      ref="viewport"
      :aria-describedby="countId"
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
          :ref="measureRow"
          :class="
            cn(
              'absolute top-0 left-0 flex gap-4 px-4 leading-6',
              wrapLines ? 'w-full whitespace-pre-wrap' : 'w-max min-w-full whitespace-pre',
              ROW_TONES[levelSeverity(lineAt(row.index).level)],
            )
          "
          data-log-line
          :data-index="row.index"
          :style="{
            height: wrapLines ? undefined : `${ROW_HEIGHT}px`,
            transform: `translateY(${row.start}px)`,
          }"
        >
          <span class="shrink-0 text-muted-foreground">{{ formatTime(lineAt(row.index).time) }}</span>
          <span
            :class="LEVEL_TONES[levelSeverity(lineAt(row.index).level)]"
            class="w-11 shrink-0"
          >{{ levelWord(lineAt(row.index).level) }}</span>
          <span :class="wrapLines && 'min-w-0 break-all'" data-log-message>{{
            lineAt(row.index).message
          }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script lang="ts" setup>
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  useId,
  useTemplateRef,
  watch,
  type ComponentPublicInstance,
} from "vue";
import { useVirtualizer } from "@tanstack/vue-virtual";
import { format, isValid } from "date-fns";
import { cn } from "@/lib/utils";
import { APIClient } from "@/api/APIClient";
import { MAX_LOG_LINES, useLogsStore } from "@/store/logStore";
import type { LevelFilter, LogEvent } from "@/types/Logs";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import CopyButton from "@/components/common/CopyButton.vue";
import SegmentedControl from "@/components/common/SegmentedControl.vue";
import {
  filterLogs,
  formatLogLines,
  levelSeverity,
  levelWord,
  parseLine,
  parseTextFilter,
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
  error: "bg-log-error text-log-error-foreground",
  warning: "bg-log-warning text-log-warning-foreground",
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
const countId = useId();
const wrapLines = ref(false);

const textFilter = computed(() => parseTextFilter(store.searchFilter));
const visibleLines = computed(() => filterLogs(store.logs, textFilter.value, store.levelFilter));

const virtualizer = useVirtualizer(
  computed(() => {
    const lines = visibleLines.value;
    return {
      count: lines.length,
      getItemKey: (index: number) => lines[index]?.seq ?? -1 - index,
      getScrollElement: () => viewport.value,
      estimateSize: () => ROW_HEIGHT,
      overscan: 12,
      anchorTo: "end" as const,
    };
  }),
);

const measureRow = (row: Element | ComponentPublicInstance | null) => {
  if (wrapLines.value && row instanceof Element) virtualizer.value.measureElement(row);
};

watch(wrapLines, async () => {
  await nextTick();
  virtualizer.value.measure();
});

const lineAt = (index: number): LogEvent =>
  visibleLines.value[index] ?? { time: "", level: "", message: "" };

const formatTime = (time: string): string => {
  const date = new Date(time);
  return isValid(date) ? format(date, "HH:mm:ss") : "--:--:--";
};

const visibleText = (): string => formatLogLines(visibleLines.value, formatTime);

const countText = computed(() => {
  const shown = NUMBER_FORMAT.format(visibleLines.value.length);
  if (store.capped) {
    const last = NUMBER_FORMAT.format(MAX_LOG_LINES);
    return visibleLines.value.length === store.logs.length
      ? `Showing the last ${last} lines`
      : `Showing ${shown} of the last ${last} lines`;
  }
  const total = NUMBER_FORMAT.format(store.logs.length);
  return shown === total ? `${total} lines` : `Showing ${shown} of ${total} lines`;
});

const emptyText = computed(() =>
  store.logs.length === 0 ? "Waiting for new log lines…" : "No lines match the filters.",
);

const scrollToNewest = async () => {
  await nextTick();
  if (visibleLines.value.length > 0) virtualizer.value.scrollToEnd();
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

watch(visibleLines, () => {
  if (store.scrollOnNewLog) void scrollToNewest();
});

let source: EventSource | undefined;

onMounted(() => {
  store.scrollOnNewLog = true;
  store.clearLogs();
  source = APIClient.events.logs();
  source.onmessage = (event: MessageEvent<string>) => {
    const entry = parseLine(event.data);
    if (entry) store.addLog(entry);
  };
});

onBeforeUnmount(() => source?.close());
</script>
