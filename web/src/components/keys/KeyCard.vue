<template>
  <section
    :aria-labelledby="titleId"
    class="flex flex-col rounded-lg border border-border bg-card text-card-foreground"
  >
    <div class="flex flex-wrap items-center gap-x-5 gap-y-3 p-4 sm:p-5">
      <div class="flex min-w-0 flex-[1_1_260px] flex-col gap-0.5">
        <div class="flex flex-wrap items-center gap-2.5">
          <h2
            :id="titleId"
            ref="heading"
            class="scroll-mt-20 rounded-sm text-lg font-semibold break-words focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            tabindex="-1"
          >
            {{ apiKey.name }}
          </h2>
          <Skeleton v-if="isLoading" class="h-5 w-20 rounded-full" />
          <KeyHealthBadge v-else :health="health" />
        </div>
        <Skeleton v-if="isLoading" class="mt-1 h-4 w-60 max-w-full" />
        <template v-else>
          <p class="text-muted-foreground">
            {{ summary.before }}<RelativeTime v-if="summary.time" :value="summary.time" />{{
              summary.after
            }}
          </p>
          <p v-if="failure" class="break-words">{{ failure }}</p>
        </template>
      </div>

      <div class="flex w-full flex-wrap items-center gap-2 sm:w-auto">
        <code
          class="w-full rounded-md border border-border bg-background px-3 py-2.5 font-mono text-[13px] break-all sm:w-auto sm:max-w-72"
        >
          <template v-if="revealed">{{ apiKey.key }}</template>
          <template v-else>
            <span aria-hidden="true">{{ maskKey(apiKey.key) }}</span>
            <span class="sr-only">Hidden key ending in {{ keyEnding(apiKey.key) }}</span>
          </template>
        </code>
        <div class="flex w-full gap-2 sm:w-auto">
          <CopyButton class="flex-1 sm:flex-none" subject="API key" :value="apiKey.key" />
          <Button class="min-h-11 flex-1 px-3.5 sm:flex-none" variant="outline" @click="connectOpen = true">
            QR code<span class="sr-only"> for {{ apiKey.name }}</span>
          </Button>
          <DropdownMenu :modal="false">
            <DropdownMenuTrigger as-child>
              <Button
                ref="menuTrigger"
                :aria-label="`More actions for ${apiKey.name}`"
                class="size-11 shrink-0 text-muted-foreground"
                size="icon"
                variant="ghost"
              >
                <EllipsisIcon aria-hidden="true" class="size-5" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" class="min-w-40">
              <DropdownMenuItem class="min-h-11" @select="revealed = !revealed">
                {{ revealed ? "Hide key" : "Show key" }}
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem class="min-h-11" variant="destructive" @select="deleteOpen = true">
                Delete key
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>
    </div>

    <div class="border-t border-border px-2 py-1 sm:px-3">
      <Button
        :aria-controls="regionId"
        :aria-expanded="expanded"
        class="min-h-11 w-full justify-between px-2 sm:w-auto sm:justify-start"
        variant="ghost"
        @click="emit('update:expanded', !expanded)"
      >
        <span>
          {{ expanded ? "Hide details" : "Show details" }}<span class="sr-only"> for {{ apiKey.name }}</span>
        </span>
        <ChevronDownIcon
          aria-hidden="true"
          :class="cn('transition-transform motion-reduce:transition-none', expanded && 'rotate-180')"
        />
      </Button>
    </div>

    <div
      :id="regionId"
      :aria-label="`Details for ${apiKey.name}`"
      class="border-t border-border pt-4 sm:pt-5"
      :hidden="!expanded"
      role="region"
    >
      <KeyDetails v-if="expanded" :key-value="apiKey.key" />
    </div>

    <ConnectDeviceDialog v-model:open="connectOpen" :api-key="apiKey" />

    <ConfirmDialog
      v-model:open="deleteOpen"
      confirm-label="Delete key"
      description="Devices that use it stop syncing, and the server deletes this key's synced library and all its backups. This cannot be undone."
      pending-label="Deleting…"
      :pending="deleteKey.isPending.value"
      :title="deleteTitle"
      @close-auto-focus="returnFocusToMenu"
      @confirm="deleteKey.mutate()"
    />
  </section>
</template>

<script lang="ts" setup>
import { computed, ref, useId, useTemplateRef } from "vue";
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { ChevronDownIcon, EllipsisIcon } from "@lucide/vue";
import { toast } from "vue-sonner";
import { cn } from "@/lib/utils";
import { focusElement } from "@/lib/focus";
import { APIClient } from "@/api/APIClient";
import { syncKeys } from "@/api/syncQueries";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import ConnectDeviceDialog from "./ConnectDeviceDialog.vue";
import CopyButton from "@/components/common/CopyButton.vue";
import KeyDetails from "./KeyDetails.vue";
import KeyHealthBadge from "./KeyHealthBadge.vue";
import RelativeTime from "@/components/common/RelativeTime.vue";
import { useKeyStatus } from "./useKeyStatus";
import { failureMessage, keyEnding, maskKey, statusSummary } from "./syncKeyModel";
import { explainFailure } from "./syncFailure";

const props = defineProps<{ apiKey: APIKey; expanded: boolean }>();
const emit = defineEmits<{ "update:expanded": [expanded: boolean]; deleted: [] }>();

const titleId = useId();
const regionId = useId();
const heading = useTemplateRef<HTMLElement>("heading");
const menuTrigger = useTemplateRef<InstanceType<typeof Button>>("menuTrigger");
const queryClient = useQueryClient();
const revealed = ref(false);
const connectOpen = ref(false);
const deleteOpen = ref(false);

const { status, health, isLoading } = useKeyStatus(props.apiKey.key);
const summary = computed(() => statusSummary(status.value, health.value));
const failure = computed(() => {
  const message = failureMessage(status.value, health.value);
  if (!message) return "";
  const explanation = explainFailure(message, status.value?.last_device ?? "");
  return explanation.kind === "unknown" ? message : explanation.title;
});
const deleteTitle = computed(() => `Delete the key "${props.apiKey.name}"?`);

const returnFocusToMenu = (event: Event) => {
  event.preventDefault();
  focusElement(menuTrigger.value?.$el);
};

const deleteKey = useMutation({
  mutationFn: () => APIClient.apikeys.delete(props.apiKey.key),
  onSuccess: () => {
    toast.success(`API key "${props.apiKey.name}" deleted`);
    emit("deleted");
    void queryClient.invalidateQueries({ queryKey: syncKeys.apiKeys() });
  },
  onError: () => {
    toast.error("Could not delete the key. Try again.");
  },
  onSettled: () => {
    deleteOpen.value = false;
  },
});

const revealHeading = () => {
  if (!focusElement(heading.value)) return;
  heading.value?.scrollIntoView({ block: "start" });
};

defineExpose({ focusHeading: () => focusElement(heading.value), revealHeading });
</script>
