<template>
  <section :aria-labelledby="titleId" data-failure-panel>
    <Alert role="none" variant="attention">
      <CircleAlertIcon aria-hidden="true" />
      <AlertTitle class="line-clamp-none">
        <h3 :id="titleId" class="text-base font-semibold break-words">{{ explanation.title }}</h3>
      </AlertTitle>
      <AlertDescription class="flex flex-col gap-3">
        <p class="break-words">{{ explanation.detail }}</p>

        <template v-if="explanation.fix">
          <Separator class="bg-callout-attention-border" />
          <h4 class="text-[0.9375rem] font-semibold text-callout-attention-heading">How to fix it</h4>
          <p>{{ explanation.fix.text }}</p>
          <CopyField
            v-if="explanation.fix.code"
            class="bg-background"
            subject="setting name"
            :value="explanation.fix.code"
          />
          <p v-if="explanation.note" class="text-[0.8125rem]">{{ explanation.note }}</p>
        </template>

        <template v-if="explanation.nothingLost">
          <Separator class="bg-callout-attention-border" />
          <p class="flex items-center gap-2 text-callout-attention-heading">
            <ShieldCheckIcon aria-hidden="true" class="size-4 shrink-0" />
            Nothing was lost.
          </p>
        </template>

        <Button as-child class="min-h-11 self-start px-0" variant="link">
          <RouterLink :to="{ name: 'Logs' }">View logs</RouterLink>
        </Button>
      </AlertDescription>
    </Alert>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { RouterLink } from "vue-router";
import { CircleAlertIcon, ShieldCheckIcon } from "@lucide/vue";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import CopyField from "@/components/common/CopyField.vue";
import { explainFailure } from "./syncFailure";

const props = defineProps<{ status: SyncStatus; device: string }>();

const titleId = useId();
const explanation = computed(() => explainFailure(props.status.last_message, props.device));
</script>
