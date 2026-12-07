<template>
  <div class="flex flex-col border-t border-border px-4 pt-4 pb-1 sm:px-6">
    <h3
      ref="heading"
      class="mb-1 self-start rounded-sm text-sm leading-snug font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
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
      Devices appear here after their first sync.
    </p>
    <ItemGroup v-else>
      <template v-for="({ device, name, detail, states }, index) in rows" :key="device.id">
        <ItemSeparator v-if="index > 0" />
        <Item class="gap-x-4 gap-y-2 px-0" role="listitem" size="sm">
          <ItemMedia variant="icon">
            <SmartphoneIcon aria-hidden="true" />
          </ItemMedia>
          <ItemContent class="min-w-0 basis-60">
            <ItemTitle class="w-full wrap-anywhere">{{ name }}</ItemTitle>
            <ItemDescription class="line-clamp-none break-words">
              <template v-if="appLine(device)">{{ appLine(device) }} · </template>Last seen
              <RelativeTime :value="device.last_seen" /><template v-if="device.last_status === 'error'">
                · last sync failed<template v-if="device.last_message">: {{ device.last_message }}</template>
              </template>
            </ItemDescription>
            <p v-if="detail?.kind === 'id'" class="text-xs text-muted-foreground">
              ID <code class="font-mono text-xs wrap-anywhere select-all">{{ detail.id }}</code>
            </p>
            <p v-else-if="detail" class="text-sm text-muted-foreground">{{ detail.text }}</p>
          </ItemContent>
          <ItemActions class="flex-wrap gap-1 sm:gap-2">
            <template v-for="state in states" :key="state.label">
              <Popover v-if="state.title">
                <PopoverTrigger as-child>
                  <Button class="min-h-11 gap-1 px-1.5" variant="ghost">
                    <Badge as="span" :variant="state.tone">{{ state.label }}</Badge>
                    <InfoIcon aria-hidden="true" class="size-4 text-muted-foreground" />
                    <span class="sr-only"> on {{ name }}</span>
                  </Button>
                </PopoverTrigger>
                <PopoverContent align="start" class="text-sm">{{ state.title }}</PopoverContent>
              </Popover>
              <Badge v-else :variant="state.tone">{{ state.label }}</Badge>
            </template>
            <span class="flex flex-nowrap gap-1 sm:gap-2">
              <Button
                :ref="(button) => rememberRenameButton(device.id, button)"
                :aria-label="`Rename ${name}`"
                class="min-h-11 px-3 sm:px-4"
                variant="ghost"
                @click="askToRename(device)"
              >
                Rename
              </Button>
              <Button
                :ref="(button) => rememberButton(device.id, button)"
                :aria-label="`Forget ${name}`"
                class="min-h-11 px-3 sm:px-4"
                variant="ghost"
                @click="askToForget(device, $event)"
              >
                Forget
              </Button>
            </span>
          </ItemActions>
        </Item>
      </template>
    </ItemGroup>

    <ConfirmDialog
      v-model:open="confirmOpen"
      confirm-label="Forget device"
      description="It leaves this list until it syncs again, and its data stays on the server."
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
import { computed, nextTick, ref, useTemplateRef, watch, type ComponentPublicInstance } from "vue";
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { focusElement } from "@/lib/focus";
import { APIClient } from "@/api/APIClient";
import { syncKeys } from "@/api/syncQueries";
import { InfoIcon, SmartphoneIcon } from "@lucide/vue";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemGroup,
  ItemMedia,
  ItemSeparator,
  ItemTitle,
} from "@/components/ui/item";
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
  syncingDeviceIds?: ReadonlySet<string>;
}>();

const queryClient = useQueryClient();
const heading = useTemplateRef<HTMLElement>("heading");
const forgetButtons = new Map<number, Element>();
const renameButtons = new Map<number, Element>();
const renameOpen = ref(false);
const renameTargetId = ref<number | null>(null);
const renameTarget = computed(() => props.devices.find((device) => device.id === renameTargetId.value) ?? null);
const confirmOpen = ref(false);
const target = ref<SyncDevice | null>(null);
let returnTo: Element | null = null;
let removedAt: number | null = null;

const rows = computed(() =>
  props.devices.map((device) => ({
    device,
    name: deviceName(device),
    detail: deviceDetail(device),
    states: deviceStates(device, props.devices, props.seq, props.syncingDeviceIds?.has(device.device_id)),
  })),
);

const remember =
  (buttons: Map<number, Element>) => (id: number, button: Element | ComponentPublicInstance | null) => {
    const element = button && "$el" in button ? button.$el : button;
    if (element instanceof Element) buttons.set(id, element);
    else buttons.delete(id);
  };
const rememberButton = remember(forgetButtons);
const rememberRenameButton = remember(renameButtons);

const askToRename = (device: SyncDevice) => {
  renameTargetId.value = device.id;
  renameOpen.value = true;
};

const returnToRenameButton = (event: Event) => {
  event.preventDefault();
  const button = renameTarget.value ? renameButtons.get(renameTarget.value.id) : undefined;
  if (!focusElement(button)) focusElement(heading.value);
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
    void queryClient.invalidateQueries({ queryKey: syncKeys.log(props.keyValue) });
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

watch(
  () => props.devices,
  async () => {
    const id = renameTargetId.value;
    const button = id === null ? undefined : renameButtons.get(id);
    if (!button || document.activeElement !== button) return;
    await nextTick();
    if (!button.isConnected) focusElement(heading.value);
  },
);
</script>
