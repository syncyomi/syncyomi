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
    <ul v-else class="divide-y divide-border">
      <li
        v-for="device in devices"
        :key="device.id"
        class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1 py-3 sm:grid-cols-[minmax(0,1fr)_auto_auto]"
      >
        <div class="col-start-1 row-start-1 flex min-w-0 flex-col">
          <span class="font-medium break-words">{{ deviceName(device) }}</span>
          <span v-if="deviceDetail(device)" class="text-[13px] break-all text-muted-foreground">
            {{ deviceDetail(device) }}
          </span>
          <span class="text-[13px] text-muted-foreground">
            Last seen <RelativeTime :value="device.last_seen" /><template
              v-if="device.last_status === 'error'"
            >
              · last sync failed<template v-if="device.last_message">: {{ device.last_message }}</template>
            </template>
          </span>
        </div>
        <span
          v-if="deviceStates(device, seq).length"
          class="col-start-1 row-start-2 flex flex-wrap gap-x-3 sm:col-start-2 sm:row-start-1"
        >
          <span
            v-for="state in deviceStates(device, seq)"
            :key="state.label"
            :class="TONE_CLASSES[state.tone]"
            class="text-[13px] font-medium"
            :title="state.title"
          >
            {{ state.label }}
          </span>
        </span>
        <Button
          :ref="(button) => rememberButton(device.id, button)"
          :aria-label="`Forget ${deviceName(device)}`"
          class="col-start-2 row-span-2 row-start-1 min-h-11 px-3 text-muted-foreground sm:col-start-3 sm:row-span-1"
          variant="ghost"
          @click="askToForget(device, $event)"
        >
          Forget
        </Button>
      </li>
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
  </div>
</template>

<script lang="ts" setup>
import { nextTick, ref, useTemplateRef, watch, type ComponentPublicInstance } from "vue";
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { focusElement } from "@/lib/focus";
import { APIClient } from "@/api/APIClient";
import { syncKeys } from "@/api/syncQueries";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import RelativeTime from "@/components/common/RelativeTime.vue";
import { deviceDetail, deviceName, deviceStates, type StateTone } from "./syncKeyModel";

const TONE_CLASSES = {
  good: "text-green-700 dark:text-green-300",
  attention: "text-amber-700 dark:text-amber-300",
} satisfies Record<StateTone, string>;

const props = defineProps<{
  keyValue: string;
  devices: readonly SyncDevice[];
  seq: number | undefined;
  isLoading: boolean;
}>();

const queryClient = useQueryClient();
const heading = useTemplateRef<HTMLElement>("heading");
const forgetButtons = new Map<number, Element>();
const confirmOpen = ref(false);
const target = ref<SyncDevice | null>(null);
let returnTo: Element | null = null;
let removedAt: number | null = null;

const rememberButton = (id: number, button: Element | ComponentPublicInstance | null) => {
  const element = button && "$el" in button ? button.$el : button;
  if (element instanceof Element) forgetButtons.set(id, element);
  else forgetButtons.delete(id);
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
