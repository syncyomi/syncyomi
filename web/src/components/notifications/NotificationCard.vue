<template>
  <section
    :aria-labelledby="titleId"
    class="flex flex-col rounded-lg border border-border bg-card text-card-foreground"
  >
    <div class="flex items-center gap-4 px-4 py-4 sm:px-5">
      <div class="flex min-w-0 flex-1 flex-col">
        <h2
          :id="titleId"
          ref="heading"
          class="self-start rounded-sm text-base font-semibold break-words focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          tabindex="-1"
        >
          {{ notification.name }}
        </h2>
        <span class="text-muted-foreground">
          {{ typeLabel(notification.type) }}<template v-if="!notification.enabled"> · turned off</template>
        </span>
      </div>
      <label class="flex min-h-11 shrink-0 cursor-pointer items-center gap-3">
        <span class="text-sm text-muted-foreground">{{ notification.enabled ? "On" : "Off" }}</span>
        <Switch
          :aria-label="`Send to ${notification.name}`"
          class="h-6 w-11 [&_[data-slot=switch-thumb]]:size-5"
          :model-value="notification.enabled"
          @update:model-value="toggle.mutate(Boolean($event))"
        />
      </label>
    </div>
    <div class="flex flex-wrap items-center gap-2 border-t border-border px-4 py-3 sm:px-5">
      <span :id="eventsLabelId" class="mr-1 text-[13px] text-muted-foreground">Sends when</span>
      <ul v-if="events.length" :aria-labelledby="eventsLabelId" class="flex flex-wrap gap-2">
        <li
          v-for="event in events"
          :key="event"
          class="rounded-full border border-input px-2.5 py-0.5 text-[13px]"
        >
          {{ eventPhrase(event) }}
        </li>
      </ul>
      <span v-else class="text-[13px] text-muted-foreground">No events chosen yet</span>
      <span class="grow" />
      <Button
        :aria-disabled="sendTest.isPending.value ? 'true' : undefined"
        :aria-label="`Send a test to ${notification.name}`"
        class="min-h-11 px-3 text-primary aria-disabled:opacity-60"
        variant="ghost"
        @click="sendTest.isPending.value || sendTest.mutate()"
      >
        Send a test
      </Button>
      <Button
        :aria-label="`Edit ${notification.name}`"
        class="min-h-11 px-3.5"
        variant="outline"
        @click="emit('edit')"
      >
        Edit
      </Button>
    </div>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId, useTemplateRef } from "vue";
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import type { Notification } from "@/types/Notification";
import { APIClient } from "@/api/APIClient";
import { focusElement } from "@/lib/focus";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { describeDeliveryError } from "./deliveryError";
import { eventPhrase, typeLabel } from "./notificationModel";

const NOTIFICATIONS_KEY = ["notifications"] as const;

const props = defineProps<{ notification: Notification }>();
const emit = defineEmits<{ edit: [] }>();

const titleId = useId();
const eventsLabelId = useId();
const heading = useTemplateRef<HTMLElement>("heading");
const queryClient = useQueryClient();
const events = computed(() => props.notification.events ?? []);

const toggle = useMutation({
  scope: { id: `notification-${props.notification.id}` },
  mutationFn: (enabled: boolean) =>
    APIClient.notifications.update({ ...props.notification, enabled }),
  onMutate: async (enabled: boolean) => {
    await queryClient.cancelQueries({ queryKey: NOTIFICATIONS_KEY });
    const previous = queryClient.getQueryData<Notification[]>(NOTIFICATIONS_KEY);
    queryClient.setQueryData<Notification[]>(NOTIFICATIONS_KEY, (current) =>
      current?.map((item) => (item.id === props.notification.id ? { ...item, enabled } : item)),
    );
    return { previous };
  },
  onError: (_error, enabled, context) => {
    queryClient.setQueryData(NOTIFICATIONS_KEY, context?.previous);
    toast.error(`Could not turn ${props.notification.name} ${enabled ? "on" : "off"}. Try again.`);
  },
  onSettled: () => {
    void queryClient.invalidateQueries({ queryKey: NOTIFICATIONS_KEY });
  },
});

const sendTest = useMutation({
  mutationFn: () => APIClient.notifications.test(props.notification),
  onSuccess: () => {
    toast.success(
      `Test message sent to ${props.notification.name}. Check ${typeLabel(props.notification.type)}.`,
    );
  },
  onError: (error) => {
    toast.error(describeDeliveryError(error));
  },
});

defineExpose({ focusHeading: () => focusElement(heading.value) });
</script>
