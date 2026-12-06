<template>
  <section
    :aria-labelledby="titleId"
    class="flex flex-col rounded-lg border border-border bg-card text-card-foreground"
  >
    <div class="flex flex-wrap items-center gap-x-5 gap-y-3 p-4 sm:p-5">
      <div class="flex min-w-0 flex-[1_1_260px] flex-col gap-0.5">
        <div class="flex flex-wrap items-center gap-2.5">
          <h2 :id="titleId" class="text-lg font-semibold break-words">{{ apiKey.name }}</h2>
          <Skeleton v-if="isLoading" class="h-5 w-20 rounded-full" />
          <Badge v-else :class="HEALTH_PILLS[health].tone" variant="secondary">
            {{ HEALTH_PILLS[health].label }}
          </Badge>
        </div>
        <Skeleton v-if="isLoading" class="mt-1 h-4 w-60 max-w-full" />
        <template v-else>
          <p class="text-muted-foreground">
            <template v-if="health === 'not-used'">
              Add this key in the app's sync settings, or scan its QR code, to start.
            </template>
            <template v-else-if="health === 'syncing'">
              Syncing now<template v-if="status?.last_device"> from {{ status.last_device }}</template>
            </template>
            <template v-else-if="health === 'failed'">
              <template v-if="status?.last_event_at">
                {{ status.last_device || "A device" }} tried
                <RelativeTime :value="status.last_event_at" />
              </template>
              <template v-else>The last sync failed</template>
            </template>
            <template v-else-if="status?.last_synced_at">
              Last synced <RelativeTime :value="status.last_synced_at" /><template
                v-if="status.last_device"
              >
                from {{ status.last_device }}</template
              >
            </template>
            <template v-else>Nothing uploaded yet</template>
          </p>
          <p v-if="health === 'failed' && status?.last_message" class="break-words">
            {{ status.last_message }}
          </p>
        </template>
      </div>

      <div class="flex w-full flex-wrap items-center gap-2 sm:w-auto">
        <code
          class="w-full rounded-md border border-border bg-background px-3 py-2.5 font-mono text-[13px] break-all sm:w-auto sm:max-w-72"
        >{{ revealed ? apiKey.key : maskKey(apiKey.key) }}</code>
        <div class="flex w-full gap-2 sm:w-auto">
          <CopyButton class="flex-1 sm:flex-none" subject="API key" :value="apiKey.key" />
          <Button class="min-h-11 flex-1 px-3.5 sm:flex-none" variant="outline" @click="qrOpen = true">
            QR code
          </Button>
          <DropdownMenu :modal="false">
            <DropdownMenuTrigger as-child>
              <Button
                :id="menuTriggerId"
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
        {{ expanded ? "Hide details" : "Show details" }}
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
      <KeyDetails v-if="expanded" :api-key="apiKey.key" />
    </div>

    <KeyQrDialog v-model:open="qrOpen" :api-key="apiKey" />

    <AlertDialog v-model:open="deleteOpen">
      <AlertDialogContent @close-auto-focus="returnFocusToMenu">
        <AlertDialogHeader>
          <AlertDialogTitle class="break-words">Delete the key "{{ apiKey.name }}"?</AlertDialogTitle>
          <AlertDialogDescription>
            Devices that use it stop syncing, and the server deletes this key's synced library and
            all its backups. This cannot be undone.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel class="min-h-11">Cancel</AlertDialogCancel>
          <AlertDialogAction
            :class="cn(buttonVariants({ variant: 'destructive' }), 'min-h-11')"
            @click="deleteKey.mutate()"
          >
            Delete key
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </section>
</template>

<script lang="ts" setup>
import { computed, ref, useId } from "vue";
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { ChevronDownIcon, EllipsisIcon } from "@lucide/vue";
import { toast } from "vue-sonner";
import { cn } from "@/lib/utils";
import { APIClient } from "@/api/APIClient";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import CopyButton from "./CopyButton.vue";
import KeyDetails from "./KeyDetails.vue";
import KeyQrDialog from "./KeyQrDialog.vue";
import RelativeTime from "./RelativeTime.vue";
import { useKeyStatus } from "./useKeyStatus";
import { keyHealth, maskKey, type KeyHealth } from "./syncKeyModel";

const NEUTRAL_PILL = "bg-secondary text-secondary-foreground";

const HEALTH_PILLS = {
  "in-sync": {
    label: "In sync",
    tone: "bg-green-100 text-green-800 dark:bg-[#0F2A1A] dark:text-green-300",
  },
  syncing: {
    label: "Syncing",
    tone: "bg-blue-100 text-blue-800 dark:bg-blue-950 dark:text-blue-300",
  },
  failed: {
    label: "Last sync failed",
    tone: "bg-amber-100 text-amber-900 dark:bg-[#2A1F08] dark:text-amber-300",
  },
  cancelled: { label: "Last sync cancelled", tone: NEUTRAL_PILL },
  "not-used": { label: "Not used yet", tone: NEUTRAL_PILL },
} satisfies Record<KeyHealth, { label: string; tone: string }>;

const props = defineProps<{ apiKey: APIKey; expanded: boolean }>();
const emit = defineEmits<{ "update:expanded": [expanded: boolean] }>();

const titleId = useId();
const regionId = useId();
const menuTriggerId = useId();
const queryClient = useQueryClient();
const revealed = ref(false);
const qrOpen = ref(false);
const deleteOpen = ref(false);

const { status, isLoading } = useKeyStatus(props.apiKey.key);
const health = computed(() => keyHealth(status.value));

const returnFocusToMenu = (event: Event) => {
  event.preventDefault();
  document.getElementById(menuTriggerId)?.focus();
};

const deleteKey = useMutation({
  mutationFn: () => APIClient.apikeys.delete(props.apiKey.key),
  onSuccess: () => {
    toast.success(`API key "${props.apiKey.name}" deleted`);
    void queryClient.invalidateQueries({ queryKey: ["apiKeys"] });
  },
  onError: () => {
    toast.error("Could not delete the key. Try again.");
  },
});
</script>
