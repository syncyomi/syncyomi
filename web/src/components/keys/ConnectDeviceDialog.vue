<template>
  <Dialog v-model:open="open">
    <DialogContent
      class="max-h-[calc(100svh-2rem)] gap-0 overflow-y-auto p-0 text-sm leading-normal sm:max-w-170"
      @close-auto-focus="emit('closeAutoFocus', $event)"
    >
      <DialogHeader class="px-4 pt-5 pb-4 text-left sm:px-6 sm:pt-6">
        <DialogTitle class="pr-10 text-xl leading-tight tracking-[-0.01em] break-words">
          Connect a device to "{{ apiKey.name }}"
        </DialogTitle>
        <DialogDescription>
          Three steps, about a minute. This window notices on its own when the device connects.
        </DialogDescription>
      </DialogHeader>

      <ol class="flex flex-col">
        <li :class="STEP_CLASS">
          <span aria-hidden="true" :class="NUMBER_CLASS">1</span>
          <div class="flex min-w-0 flex-1 flex-col gap-0.5">
            <h3 class="text-[15px] font-semibold">Open the sync settings in the app</h3>
            <p class="text-muted-foreground">
              On the device, go to Settings, then Data and storage, and pick SyncYomi as the sync service.
            </p>
          </div>
        </li>

        <li :class="STEP_CLASS">
          <span aria-hidden="true" :class="NUMBER_CLASS">2</span>
          <div class="flex min-w-0 flex-1 flex-col gap-3">
            <div class="flex flex-col gap-0.5">
              <h3 class="text-[15px] font-semibold">Scan this code, or type the two values</h3>
              <p class="text-muted-foreground">The code fills in the key for you.</p>
            </div>
            <div class="flex flex-wrap items-start gap-4">
              <div
                aria-label="QR code with the API key"
                class="shrink-0 overflow-hidden rounded-lg bg-white"
                role="img"
              >
                <Qrcode
                  background="#ffffff"
                  foreground="#000000"
                  level="Q"
                  :margin="4"
                  render-as="svg"
                  :size="148"
                  :value="apiKey.key"
                />
              </div>
              <div class="flex min-w-0 flex-[1_1_240px] flex-col gap-3">
                <div class="flex flex-col gap-1">
                  <span :id="addressLabelId" class="text-[13px] text-muted-foreground">Server address</span>
                  <div class="flex flex-wrap gap-2">
                    <code :aria-labelledby="addressLabelId" :class="VALUE_CLASS">{{ serverAddress }}</code>
                    <CopyButton class="shrink-0" subject="server address" :value="serverAddress" />
                  </div>
                </div>
                <div class="flex flex-col gap-1">
                  <span :id="keyLabelId" class="text-[13px] text-muted-foreground">API key</span>
                  <div class="flex flex-wrap gap-2">
                    <code :aria-labelledby="keyLabelId" :class="VALUE_CLASS">
                      <template v-if="revealed">{{ apiKey.key }}</template>
                      <template v-else>
                        <span aria-hidden="true">{{ maskKey(apiKey.key) }}</span>
                        <span class="sr-only">Hidden key ending in {{ keyEnding(apiKey.key) }}</span>
                      </template>
                    </code>
                    <div class="flex gap-2">
                      <Button
                        :aria-label="`${revealed ? 'Hide' : 'Show'} API key`"
                        class="min-h-11 min-w-16 px-3"
                        type="button"
                        variant="outline"
                        @click="revealed = !revealed"
                      >
                        {{ revealed ? "Hide" : "Show" }}
                      </Button>
                      <CopyButton subject="API key" :value="apiKey.key" />
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </li>

        <li :class="STEP_CLASS">
          <span aria-hidden="true" :class="NUMBER_CLASS">3</span>
          <div class="flex min-w-0 flex-1 flex-col gap-2.5">
            <div class="flex flex-col gap-0.5">
              <h3 class="text-[15px] font-semibold">Tap "Sync now" in the app</h3>
              <p class="text-muted-foreground">
                The first sync sends the whole library, so it can take a minute on a large one.
              </p>
            </div>
            <ConnectionWatch :api-key="apiKey" />
          </div>
        </li>
      </ol>

      <div
        v-if="helpOpen"
        :id="helpId"
        class="flex flex-col gap-2 border-t border-border px-4 py-4 sm:px-6"
      >
        <h3 class="text-[15px] font-semibold">If the device does not connect</h3>
        <ul class="flex list-disc flex-col gap-1 pl-5 text-muted-foreground">
          <li>Open the server address in the device's browser. It should show the SyncYomi sign-in page.</li>
          <li>If the server is behind a reverse proxy with HTTPS, the address starts with https://.</li>
          <li>Copy the key in full, with no space before or after it.</li>
          <li>
            Each request the device makes shows in the
            <RouterLink :class="INLINE_LINK" :to="{ name: 'Logs' }">server logs</RouterLink>.
          </li>
        </ul>
      </div>

      <div class="flex flex-wrap items-center gap-3 border-t border-border px-4 py-4 sm:px-6">
        <Button
          :aria-controls="helpOpen ? helpId : undefined"
          :aria-expanded="helpOpen"
          class="-ml-2 min-h-11 grow justify-start px-2 font-medium text-link hover:bg-transparent hover:underline sm:grow-0"
          type="button"
          variant="ghost"
          @click="helpOpen = !helpOpen"
        >
          It is not connecting
        </Button>
        <Button class="ml-auto min-h-11 px-5" type="button" @click="open = false">Done</Button>
      </div>
    </DialogContent>
  </Dialog>
</template>

<script lang="ts" setup>
import { computed, ref, useId, watch } from "vue";
import { RouterLink } from "vue-router";
import Qrcode from "qrcode.vue";
import { baseUrl } from "@/utils";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import CopyButton from "@/components/common/CopyButton.vue";
import ConnectionWatch from "./ConnectionWatch.vue";
import { keyEnding, maskKey } from "./syncKeyModel";

const STEP_CLASS = "flex gap-3.5 border-t border-border px-4 py-4 sm:px-6";
const NUMBER_CLASS =
  "inline-flex size-7 shrink-0 items-center justify-center rounded-full bg-secondary text-[13px] font-semibold text-secondary-foreground";
const VALUE_CLASS =
  "min-w-0 flex-[1_1_160px] rounded-md border border-border bg-background px-3 py-2.5 font-mono text-[13px] break-all";
const INLINE_LINK =
  "rounded-sm font-medium text-link underline-offset-2 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring";

defineProps<{ apiKey: APIKey }>();
const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ closeAutoFocus: [event: Event] }>();

const addressLabelId = useId();
const keyLabelId = useId();
const helpId = useId();
const revealed = ref(false);
const helpOpen = ref(false);

const serverAddress = computed(() =>
  new URL(baseUrl(), window.location.origin).href.replace(/\/$/, ""),
);

watch(open, (isOpen) => {
  if (isOpen) return;
  revealed.value = false;
  helpOpen.value = false;
});
</script>
