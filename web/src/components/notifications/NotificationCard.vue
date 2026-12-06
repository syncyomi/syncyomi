<template>
  <section :aria-labelledby="titleId">
    <Card class="gap-0 py-0">
      <CardHeader class="gap-0 px-4 py-4 sm:px-5">
        <h2
          :id="titleId"
          ref="heading"
          class="min-w-0 self-start justify-self-start rounded-sm text-base font-semibold break-words focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          tabindex="-1"
        >
          {{ notification.name }}
        </h2>
        <CardDescription>
          {{ typeLabel(notification.type) }}<template v-if="notification.quiet_routine"> · quiet</template
          ><template v-if="!notification.enabled"> · off</template>
        </CardDescription>
        <CardAction class="self-center">
          <Field class="gap-3" orientation="horizontal">
            <FieldLabel class="font-normal text-muted-foreground" :for="switchId">
              {{ notification.enabled ? "On" : "Off" }}
            </FieldLabel>
            <Switch
              :id="switchId"
              :aria-label="`Send to ${notification.name}`"
              :model-value="notification.enabled"
              @update:model-value="toggle.mutate(Boolean($event))"
            />
          </Field>
        </CardAction>
      </CardHeader>
      <Separator />
      <CardFooter class="flex-wrap gap-2 px-4 py-3 sm:px-5">
        <span :id="eventsLabelId" class="mr-1 text-[0.8125rem] text-muted-foreground">Sends when</span>
        <ul v-if="events.length" :aria-labelledby="eventsLabelId" class="flex flex-wrap gap-2">
          <li v-for="event in events" :key="event">
            <Badge class="text-[0.8125rem] font-normal" variant="outline">{{ eventPhrase(event) }}</Badge>
          </li>
        </ul>
        <span v-else class="text-[0.8125rem] text-muted-foreground">No events chosen</span>
        <span class="grow" />
        <Button
          :aria-disabled="sendTest.isPending.value ? 'true' : undefined"
          :aria-label="`Send test to ${notification.name}`"
          class="min-h-11 px-3 text-link aria-disabled:opacity-60"
          variant="ghost"
          @click="sendTest.isPending.value || sendTest.mutate()"
        >
          Send test
        </Button>
        <Button
          :aria-label="`Edit ${notification.name}`"
          class="min-h-11 px-3.5"
          variant="outline"
          @click="emit('edit')"
        >
          Edit
        </Button>
      </CardFooter>
    </Card>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId, useTemplateRef } from "vue";
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import type { Notification } from "@/types/Notification";
import { APIClient } from "@/api/APIClient";
import { focusElement } from "@/lib/focus";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardDescription, CardFooter, CardHeader } from "@/components/ui/card";
import { Field, FieldLabel } from "@/components/ui/field";
import { Separator } from "@/components/ui/separator";
import { Switch } from "@/components/ui/switch";
import { describeDeliveryError } from "./deliveryError";
import { eventPhrase, typeLabel } from "./notificationModel";

const NOTIFICATIONS_KEY = ["notifications"] as const;

const props = defineProps<{ notification: Notification }>();
const emit = defineEmits<{ edit: [] }>();

const titleId = useId();
const eventsLabelId = useId();
const switchId = useId();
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
      `Test sent to ${props.notification.name}`,
    );
  },
  onError: (error) => {
    toast.error(describeDeliveryError(error));
  },
});

defineExpose({ focusHeading: () => focusElement(heading.value) });
</script>
