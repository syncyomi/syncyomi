<template>
  <Dialog v-model:open="open">
    <DialogContent
      class="flex max-h-[calc(100svh-2rem)] flex-col gap-0 overflow-hidden p-0 text-sm leading-normal sm:max-w-170"
      @close-auto-focus="emit('closeAutoFocus', $event)"
    >
      <DialogHeader class="shrink-0 px-4 pt-5 pb-4 text-left sm:px-6 sm:pt-6">
        <DialogTitle class="pr-10 text-xl leading-tight tracking-[-0.01em] break-words">
          Connect a device to "{{ apiKey.name }}"
        </DialogTitle>
        <DialogDescription>
          Three steps, about a minute. This window notices on its own when the device connects.
        </DialogDescription>
      </DialogHeader>

      <Collapsible v-model:open="helpOpen" class="flex min-h-0 flex-1 flex-col">
        <div class="min-h-0 flex-1 overflow-y-auto">
          <ol class="flex flex-col" role="list">
            <Item as="li" :class="STEP_CLASS" variant="outline">
              <ItemMedia><StepNumber state="plain" :step="1" /></ItemMedia>
              <ItemContent class="min-w-0 gap-0.5">
                <ItemTitle><h3 class="text-[15px] font-semibold">Open the sync settings in the app</h3></ItemTitle>
                <ItemDescription class="line-clamp-none">
                  On the device, go to Settings, then Data and storage, and pick SyncYomi as the sync service.
                </ItemDescription>
              </ItemContent>
            </Item>

            <Item as="li" :class="STEP_CLASS" variant="outline">
              <ItemMedia><StepNumber state="plain" :step="2" /></ItemMedia>
              <ItemContent class="min-w-0 gap-3">
                <div class="flex flex-col gap-0.5">
                  <ItemTitle><h3 class="text-[15px] font-semibold">Scan this code, or type the two values</h3></ItemTitle>
                  <ItemDescription class="line-clamp-none">The code fills in the key for you.</ItemDescription>
                </div>
                <div class="flex flex-wrap items-stretch gap-4">
                  <div
                    aria-label="QR code with the API key"
                    class="shrink-0 self-start overflow-hidden rounded-lg bg-white"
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
                  <dl class="flex min-w-0 flex-[1_1_240px] flex-col justify-between gap-3">
                    <div class="flex flex-col gap-1">
                      <dt class="text-[13px] text-muted-foreground">Server address</dt>
                      <dd v-if="address.kind === 'reachable'">
                        <CopyField subject="server address" :value="address.address" />
                      </dd>
                      <dd v-else-if="address.kind === 'network'" class="flex flex-col gap-1">
                        <CopyField subject="server address" :value="address.addresses[0]" />
                        <p class="text-[13px] text-muted-foreground">This computer's address on your network.</p>
                        <template v-if="otherAddresses.length > 0">
                          <p class="mt-2 text-[13px] text-muted-foreground">Or, on another network:</p>
                          <CopyField
                            v-for="other in otherAddresses"
                            :key="other"
                            :subject="`server address ${other}`"
                            :value="other"
                          />
                        </template>
                      </dd>
                      <dd v-else class="text-sm text-muted-foreground" role="note">
                        A phone can't reach localhost. Use this server's network address or domain.
                      </dd>
                    </div>
                    <div class="flex flex-col gap-1">
                      <dt class="text-[13px] text-muted-foreground">API key</dt>
                      <dd>
                        <CopyField subject="API key" :value="apiKey.key">
                          <template v-if="revealed">{{ apiKey.key }}</template>
                          <template v-else>
                            <span aria-hidden="true">{{ maskKey(apiKey.key) }}</span>
                            <span class="sr-only">Hidden key ending in {{ keyEnding(apiKey.key) }}</span>
                          </template>
                          <template #actions>
                            <InputGroupButton
                              :aria-label="`${revealed ? 'Hide' : 'Show'} API key`"
                              class="px-3.5"
                              size="sm"
                              type="button"
                              @click="revealed = !revealed"
                            >
                              {{ revealed ? "Hide" : "Show" }}
                            </InputGroupButton>
                          </template>
                        </CopyField>
                      </dd>
                    </div>
                  </dl>
                </div>
              </ItemContent>
            </Item>

            <Item as="li" :class="STEP_CLASS" variant="outline">
              <ItemMedia><StepNumber state="plain" :step="3" /></ItemMedia>
              <ItemContent class="min-w-0 gap-2.5">
                <div class="flex flex-col gap-0.5">
                  <ItemTitle><h3 class="text-[15px] font-semibold">Tap "Sync now" in the app</h3></ItemTitle>
                  <ItemDescription class="line-clamp-none">
                    The first sync sends the whole library, so it can take a minute on a large one.
                  </ItemDescription>
                </div>
                <ConnectionWatch :api-key="apiKey" />
              </ItemContent>
            </Item>
          </ol>

          <CollapsibleContent
            ref="help"
            class="overflow-hidden border-t border-border data-[state=closed]:animate-collapsible-up data-[state=open]:animate-collapsible-down motion-reduce:animate-none"
            @animationend="showHelp"
          >
            <div class="flex flex-col gap-2 px-4 py-4 sm:px-6">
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
          </CollapsibleContent>
        </div>

        <DialogFooter class="shrink-0 flex-row flex-wrap items-center gap-3 border-t border-border px-4 py-4 sm:justify-start sm:px-6">
          <CollapsibleTrigger as-child>
            <Button class="min-h-11 grow justify-start px-0 sm:grow-0" type="button" variant="link">
              It is not connecting
              <ChevronDownIcon
                aria-hidden="true"
                :class="cn('transition-transform motion-reduce:transition-none', helpOpen && 'rotate-180')"
              />
            </Button>
          </CollapsibleTrigger>
          <Button class="ml-auto min-h-11 px-5" type="button" @click="open = false">Done</Button>
        </DialogFooter>
      </Collapsible>
    </DialogContent>
  </Dialog>
</template>

<script lang="ts" setup>
import { computed, nextTick, ref, useTemplateRef, watch } from "vue";
import { RouterLink } from "vue-router";
import { ChevronDownIcon } from "@lucide/vue";
import Qrcode from "qrcode.vue";
import { useQuery } from "@tanstack/vue-query";
import { configQuery } from "@/api/configQueries";
import { cn } from "@/lib/utils";
import { baseUrl } from "@/utils";
import { Button } from "@/components/ui/button";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { InputGroupButton } from "@/components/ui/input-group";
import { Item, ItemContent, ItemDescription, ItemMedia, ItemTitle } from "@/components/ui/item";
import CopyField from "@/components/common/CopyField.vue";
import StepNumber from "@/components/common/StepNumber.vue";
import { INLINE_LINK } from "@/components/common/linkStyles";
import ConnectionWatch from "./ConnectionWatch.vue";
import { connectAddress } from "./connectModel";
import { keyEnding, maskKey } from "./syncKeyModel";

const STEP_CLASS = "flex-nowrap items-start gap-3.5 rounded-none border-x-0 border-b-0 px-4 py-4 sm:px-6";

defineProps<{ apiKey: APIKey }>();
const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ closeAutoFocus: [event: Event] }>();

const revealed = ref(false);
const helpOpen = ref(false);
const help = useTemplateRef<{ $el: HTMLElement }>("help");

const showHelp = () => {
  if (helpOpen.value) help.value?.$el.scrollIntoView?.({ block: "nearest" });
};

watch(helpOpen, async (isOpen) => {
  if (!isOpen) return;
  await nextTick();
  showHelp();
});

const { data: config } = useQuery(configQuery);
const address = computed(() =>
  connectAddress(window.location.origin, baseUrl(), config.value?.network_addresses ?? []),
);
const otherAddresses = computed(() => (address.value.kind === "network" ? address.value.addresses.slice(1) : []));

watch(open, (isOpen) => {
  if (isOpen) return;
  revealed.value = false;
  helpOpen.value = false;
});
</script>
