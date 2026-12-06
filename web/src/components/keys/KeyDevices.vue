<template>
  <div class="flex flex-col border-t border-border px-4 pt-4 pb-2 sm:px-5">
    <h3
      ref="heading"
      class="self-start rounded-sm text-[15px] font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      tabindex="-1"
    >
      Devices
    </h3>

    <div v-if="isLoading" aria-busy="true" class="flex flex-col gap-3 py-3">
      <span class="sr-only">Loading devices</span>
      <Skeleton class="h-10 w-full" />
      <Skeleton class="h-10 w-full" />
    </div>
    <p v-else-if="!devices.length" class="py-3 text-muted-foreground">
      No devices yet. A device shows up here after its first sync.
    </p>
    <ul v-else class="flex flex-col">
      <Item
        v-for="device in devices"
        :key="device.id"
        as="li"
        class="rounded-none px-0 not-first:border-t-border"
        size="sm"
      >
        <ItemContent class="min-w-0 basis-48 gap-0.5">
          <ItemTitle class="block w-full wrap-anywhere">{{ deviceName(device) }}</ItemTitle>
          <ItemDescription v-if="deviceDetail(device)" class="line-clamp-none break-words">
            {{ deviceDetail(device) }}
          </ItemDescription>
          <ItemDescription class="line-clamp-none break-words">
            <template v-if="appLine(device)">{{ appLine(device) }} · last seen </template>
            <template v-else>Last seen </template>
            <RelativeTime :value="device.last_seen" /><template v-if="device.last_status === 'error'">
              · last sync failed<template v-if="device.last_message">: {{ device.last_message }}</template>
            </template>
          </ItemDescription>
          <div v-if="deviceStates(device, devices, seq).length" class="-ml-1.5 flex flex-wrap items-center gap-x-1">
            <template v-for="state in deviceStates(device, devices, seq)" :key="state.label">
              <Popover v-if="state.title">
                <PopoverTrigger as-child>
                  <Button class="min-h-11 gap-1 px-1.5" variant="ghost">
                    <Badge as="span" :variant="state.tone">{{ state.label }}</Badge>
                    <InfoIcon aria-hidden="true" class="size-4 text-muted-foreground" />
                    <span class="sr-only"> on {{ deviceName(device) }}</span>
                  </Button>
                </PopoverTrigger>
                <PopoverContent align="start" class="text-sm">{{ state.title }}</PopoverContent>
              </Popover>
              <Badge v-else class="mx-1.5" :variant="state.tone">{{ state.label }}</Badge>
            </template>
          </div>
        </ItemContent>
        <ItemActions>
          <Button
            :ref="(button) => rememberRenameButton(device.id, button)"
            :aria-label="`Rename ${deviceName(device)}`"
            class="px-3"
            variant="ghost"
            @click="askToRename(device)"
          >
            Rename
          </Button>
          <Button
            :ref="(button) => rememberButton(device.id, button)"
            :aria-label="`Forget ${deviceName(device)}`"
            class="px-3 text-muted-foreground"
            variant="ghost"
            @click="askToForget(device, $event)"
          >
            Forget
          </Button>
        </ItemActions>
      </Item>
    </ul>

    <ConfirmDialog
      v-model:open="confirmOpen"
      confirm-label="Forget device"
      description="It leaves this list. Its synced data stays on the server, and it comes back if it syncs again."
      pending-label="Forgetting…"
      :pending="forget.isPending.value"
      :title="target ? `Forget ${deviceName(target)}?` : ''"
      @close-auto-focus="restoreFocus"
      @confirm="target && forget.mutate(target)"
    />

    <RenameDeviceDialog
      v-model:open="renameOpen"
      :device="renameTarget"
      :key-value="keyValue"
      @close-auto-focus="returnToRenameButton"
    />
  </div>
</template>

<script lang="ts" setup>
import { nextTick, ref, useTemplateRef, watch, type ComponentPublicInstance } from "vue";
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { focusElement } from "@/lib/focus";
import { APIClient } from "@/api/APIClient";
import { syncKeys } from "@/api/syncQueries";
import { InfoIcon } from "@lucide/vue";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Item, ItemActions, ItemContent, ItemDescription, ItemTitle } from "@/components/ui/item";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Skeleton } from "@/components/ui/skeleton";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import RelativeTime from "@/components/common/RelativeTime.vue";
import RenameDeviceDialog from "./RenameDeviceDialog.vue";
import { appLine, deviceDetail, deviceName, deviceStates } from "./syncKeyModel";

const props = defineProps<{
  keyValue: string;
  devices: readonly SyncDevice[];
  seq: number | undefined;
  isLoading: boolean;
}>();

const queryClient = useQueryClient();
const heading = useTemplateRef<HTMLElement>("heading");
const forgetButtons = new Map<number, Element>();
const renameButtons = new Map<number, Element>();
const renameOpen = ref(false);
const renameTarget = ref<SyncDevice | null>(null);
const confirmOpen = ref(false);
const target = ref<SyncDevice | null>(null);
let returnTo: Element | null = null;
let removedAt: number | null = null;

const remember =
  (buttons: Map<number, Element>) => (id: number, button: Element | ComponentPublicInstance | null) => {
    const element = button && "$el" in button ? button.$el : button;
    if (element instanceof Element) buttons.set(id, element);
    else buttons.delete(id);
  };
const rememberButton = remember(forgetButtons);
const rememberRenameButton = remember(renameButtons);

const askToRename = (device: SyncDevice) => {
  renameTarget.value = device;
  renameOpen.value = true;
};

const returnToRenameButton = (event: Event) => {
  event.preventDefault();
  if (renameTarget.value) focusElement(renameButtons.get(renameTarget.value.id));
};

const askToForget = (device: SyncDevice, event: MouseEvent) => {
  target.value = device;
  returnTo = event.currentTarget instanceof Element ? event.currentTarget : null;
  confirmOpen.value = true;
};

const restoreFocus = (event: Event) => {
  event.preventDefault();
  focusElement(returnTo);
};

const forget = useMutation({
  mutationFn: (device: SyncDevice) => APIClient.sync.deleteDevice(props.keyValue, device.id),
  onSuccess: (_result, device) => {
    removedAt = props.devices.findIndex((candidate) => candidate.id === device.id);
    void queryClient.invalidateQueries({ queryKey: syncKeys.devices(props.keyValue) });
    toast.success(`${deviceName(device)} forgotten`);
  },
  onError: () => {
    toast.error("Could not forget the device. Try again.");
  },
  onSettled: () => {
    confirmOpen.value = false;
  },
});

watch(
  () => props.devices,
  async (list) => {
    if (removedAt === null) return;
    const index = removedAt;
    removedAt = null;
    await nextTick();
    const next = list[Math.min(index, list.length - 1)];
    if (!next || !focusElement(forgetButtons.get(next.id))) focusElement(heading.value);
  },
);
</script>
