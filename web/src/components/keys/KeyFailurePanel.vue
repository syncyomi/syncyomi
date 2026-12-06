<template>
  <section :aria-labelledby="titleId" :class="cn(tone.box, 'flex flex-col rounded-lg')" data-failure-panel>
    <div class="flex flex-col gap-1 p-4 sm:p-5">
      <h3 :id="titleId" :class="cn(tone.heading, 'text-base font-semibold break-words')">
        {{ explanation.title }}
      </h3>
      <p class="break-words">{{ explanation.detail }}</p>
    </div>

    <div v-if="explanation.fix" :class="cn(rowClass, 'flex flex-col gap-2 py-4')">
      <h4 :class="cn(tone.heading, 'text-[15px] font-semibold')">How to fix it</h4>
      <p>{{ explanation.fix.text }}</p>
      <div v-if="explanation.fix.code" class="flex flex-wrap items-center gap-2">
        <code
          :class="cn(tone.divider, 'min-w-0 flex-[1_1_240px] rounded-md border bg-background px-3 py-2.5 font-mono text-[13px] break-all text-foreground')"
          >{{ explanation.fix.code }}</code
        >
        <CopyButton subject="setting name" :value="explanation.fix.code" />
      </div>
      <p v-if="explanation.note" class="text-[13px]">{{ explanation.note }}</p>
    </div>

    <p v-if="explanation.nothingLost" :class="cn(rowClass, 'flex items-center gap-3 py-3.5')">
      <ShieldCheckIcon aria-hidden="true" class="size-4.5 shrink-0" />
      <span :class="tone.heading">Nothing was lost.</span>
    </p>

    <div :class="cn(rowClass, 'py-1.5')">
      <RouterLink
        class="inline-flex min-h-11 items-center rounded-sm font-medium underline underline-offset-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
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
import { CALLOUT_TONES } from "@/components/common/calloutTones";
import CopyButton from "@/components/common/CopyButton.vue";
import { explainFailure } from "./syncFailure";

const tone = CALLOUT_TONES.attention;
const rowClass = cn("border-t px-4 sm:px-5", tone.divider);

const props = defineProps<{ status: SyncStatus }>();

const titleId = useId();
const explanation = computed(() => explainFailure(props.status.last_message, props.status.last_device));
</script>
