<template>
  <section
    :aria-labelledby="titleId"
    class="flex flex-col rounded-lg border border-amber-300 bg-amber-50 text-amber-900 dark:border-[#5B4A1A] dark:bg-[#1C1708] dark:text-amber-200"
    data-failure-panel
  >
    <div class="flex flex-col gap-1 p-4 sm:p-5">
      <h3 :id="titleId" class="text-base font-semibold break-words text-amber-950 dark:text-amber-100">
        {{ explanation.title }}
      </h3>
      <p class="break-words">{{ explanation.detail }}</p>
    </div>

    <div v-if="explanation.fix" :class="cn(ROW_CLASS, 'flex flex-col gap-2 py-4')">
      <h4 class="text-[15px] font-semibold text-amber-950 dark:text-amber-100">How to fix it</h4>
      <p>{{ explanation.fix.text }}</p>
      <div v-if="explanation.fix.code" class="flex flex-wrap items-center gap-2">
        <code
          class="min-w-0 flex-[1_1_240px] rounded-md border border-amber-300 bg-background px-3 py-2.5 font-mono text-[13px] break-all text-foreground dark:border-[#5B4A1A]"
          >{{ explanation.fix.code }}</code
        >
        <CopyButton subject="config line" :value="explanation.fix.code" />
      </div>
      <p v-if="explanation.note" class="text-[13px]">{{ explanation.note }}</p>
    </div>

    <p v-if="explanation.lossNote" :class="cn(ROW_CLASS, 'flex items-center gap-3 py-3.5')">
      <ShieldCheckIcon aria-hidden="true" class="size-4.5 shrink-0" />
      <span class="text-amber-950 dark:text-amber-100">{{ LOSS_NOTE }}</span>
    </p>

    <div :class="cn(ROW_CLASS, 'py-1.5')">
      <RouterLink
        class="inline-flex min-h-11 items-center rounded-sm font-medium text-amber-900 underline underline-offset-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring dark:text-amber-200"
        :to="{ name: 'Logs' }"
      >
        Open the logs
      </RouterLink>
    </div>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { RouterLink } from "vue-router";
import { ShieldCheckIcon } from "@lucide/vue";
import { cn } from "@/lib/utils";
import CopyButton from "@/components/common/CopyButton.vue";
import { explainFailure } from "./syncFailure";

const ROW_CLASS = "border-t border-amber-300 px-4 sm:px-5 dark:border-[#5B4A1A]";
const LOSS_NOTE = "Nothing was lost. The library on the server and on your other devices is unchanged.";

const props = defineProps<{ status: SyncStatus }>();

const titleId = useId();
const explanation = computed(() => explainFailure(props.status.last_message, props.status.last_device));
</script>
