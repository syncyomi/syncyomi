<template>
  <section :aria-labelledby="headingId" class="flex flex-col border-t border-border px-4 pt-4 pb-2 sm:px-5">
    <h3 :id="headingId" class="text-[15px] font-semibold">Devices</h3>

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
          <span class="font-medium break-words" :title="deviceDetail(device)">
            {{ deviceName(device) }}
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
          v-if="deviceStates(device).length"
          class="col-start-1 row-start-2 flex flex-wrap gap-x-3 sm:col-start-2 sm:row-start-1"
        >
          <span
            v-for="state in deviceStates(device)"
            :key="state.label"
            :class="TONE_CLASSES[state.tone]"
            class="text-[13px] font-medium"
            :title="state.title"
          >
            {{ state.label }}
          </span>
        </span>
        <AlertDialog>
          <AlertDialogTrigger as-child>
            <Button
              :aria-label="`Forget ${deviceName(device)}`"
              class="col-start-2 row-span-2 row-start-1 min-h-11 px-3 text-muted-foreground sm:col-start-3 sm:row-span-1"
              variant="ghost"
            >
              Forget
            </Button>
          </AlertDialogTrigger>
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>Forget {{ deviceName(device) }}?</AlertDialogTitle>
              <AlertDialogDescription>
                It leaves this list. Its synced data stays on the server, and it comes back if it
                syncs again.
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel class="min-h-11">Cancel</AlertDialogCancel>
              <AlertDialogAction
                :class="cn(buttonVariants({ variant: 'destructive' }), 'min-h-11')"
                @click="forget.mutate(device)"
              >
                Forget device
              </AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      </li>
    </ul>
  </section>
</template>

<script lang="ts" setup>
import { useId } from "vue";
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { cn } from "@/lib/utils";
import { APIClient } from "@/api/APIClient";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import RelativeTime from "./RelativeTime.vue";
import { countOf, deviceDetail, deviceLag, deviceName } from "./syncKeyModel";

type Tone = "good" | "attention";

interface DeviceState {
  readonly label: string;
  readonly tone: Tone;
  readonly title?: string;
}

const TONE_CLASSES = {
  good: "text-green-700 dark:text-green-300",
  attention: "text-amber-700 dark:text-amber-300",
} satisfies Record<Tone, string>;

const props = defineProps<{
  apiKey: string;
  devices: readonly SyncDevice[];
  seq: number | undefined;
  isLoading: boolean;
}>();

const headingId = useId();
const queryClient = useQueryClient();

const deviceStates = (device: SyncDevice): DeviceState[] => {
  const states: DeviceState[] = [];
  if (device.protocol === "v1") {
    states.push({
      label: "Older sync method",
      tone: "attention",
      title: "Updating the app on this device makes syncing faster.",
    });
  }
  const lag = deviceLag(device, props.seq);
  if (lag === 0) {
    states.push({ label: "Up to date", tone: "good" });
  } else if (lag !== null) {
    states.push({
      label: `${countOf(lag, "sync", "syncs")} behind`,
      tone: "attention",
      title: "Syncs merged on the server that this device has not downloaded yet.",
    });
  }
  return states;
};

const forget = useMutation({
  mutationFn: (device: SyncDevice) => APIClient.sync.deleteDevice(props.apiKey, device.id),
  onSuccess: (_result, device) => {
    void queryClient.invalidateQueries({ queryKey: ["syncDevices", props.apiKey] });
    toast.success(`${deviceName(device)} forgotten`);
  },
  onError: () => {
    toast.error("Could not forget the device. Try again.");
  },
});
</script>
