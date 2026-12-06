<template>
  <form ref="formElement" class="contents" novalidate @submit.prevent="save">
    <div class="grid min-h-32 flex-1 gap-5 overflow-y-auto px-4 pt-1 pb-5 sm:px-6">
      <Field :data-invalid="errors.name ? 'true' : undefined">
        <FieldLabel :for="inputId('name')">Name</FieldLabel>
        <Input
          :id="inputId('name')"
          ref="nameInput"
          v-model="draft.name"
          :aria-describedby="describedBy('name')"
          :aria-invalid="errors.name ? 'true' : undefined"
          autocomplete="off"
          class="h-11"
        />
        <FieldError v-if="errors.name" :id="errorId('name')" role="none">{{ errors.name }}</FieldError>
      </Field>

      <Field v-for="field in fields" :key="field.key" :data-invalid="errors[field.key] ? 'true' : undefined">
        <FieldLabel :for="inputId(field.key)">{{ field.label }}</FieldLabel>
        <SecretInput
          v-if="field.secret"
          :id="inputId(field.key)"
          v-model="draft[field.key]"
          :aria-describedby="describedBy(field.key, field)"
          :aria-invalid="errors[field.key] ? 'true' : undefined"
          :noun="field.noun"
          :placeholder="field.placeholder"
        />
        <Input
          v-else
          :id="inputId(field.key)"
          v-model="draft[field.key]"
          :aria-describedby="describedBy(field.key, field)"
          :aria-invalid="errors[field.key] ? 'true' : undefined"
          autocomplete="off"
          class="h-11"
          :placeholder="field.placeholder"
        />
        <FieldDescription v-if="field.help" :id="helpId(field.key)">{{ field.help }}</FieldDescription>
        <FieldError v-if="errors[field.key]" :id="errorId(field.key)" role="none">
          {{ errors[field.key] }}
        </FieldError>
      </Field>

      <FieldSet
        ref="eventList"
        :aria-describedby="errors.events ? errorId('events') : undefined"
        class="gap-0"
        :data-invalid="errors.events ? 'true' : undefined"
      >
        <FieldLegend class="mb-1" variant="label">Sends when</FieldLegend>
        <Field class="border-b" orientation="horizontal">
          <Checkbox
            :id="allEventsId"
            class="data-[state=indeterminate]:border-primary data-[state=indeterminate]:bg-primary data-[state=indeterminate]:text-primary-foreground"
            :model-value="allEvents"
            @update:model-value="setAllEvents($event === true)"
          >
            <MinusIcon v-if="allEvents === 'indeterminate'" class="size-3.5" />
            <CheckIcon v-else class="size-3.5" />
          </Checkbox>
          <FieldLabel :for="allEventsId">All events</FieldLabel>
        </Field>
        <Field v-for="(event, index) in EVENTS" :key="event.value" orientation="horizontal">
          <Checkbox
            :id="eventId(event.value)"
            :model-value="draft.events.includes(event.value)"
            @click.capture="noteShift"
            @update:model-value="setEvent(index, $event === true)"
          />
          <FieldLabel class="font-normal" :for="eventId(event.value)" @click="noteShift">
            {{ sentenceCase(event.phrase) }}
          </FieldLabel>
        </Field>
        <FieldError v-if="errors.events" :id="errorId('events')" role="none">{{ errors.events }}</FieldError>
      </FieldSet>

      <Field class="has-[>[data-slot=field-content]]:items-center" orientation="horizontal">
        <FieldContent>
          <FieldLabel :for="quietId">Deliver routine syncs quietly</FieldLabel>
          <FieldDescription :id="quietHintId">Started, completed and cancelled syncs make no sound.</FieldDescription>
        </FieldContent>
        <Switch
          :id="quietId"
          :aria-describedby="quietHintId"
          :model-value="draft.quiet_routine"
          @update:model-value="draft.quiet_routine = Boolean($event)"
        />
      </Field>
    </div>

    <div class="flex shrink-0 flex-col gap-3 border-t px-4 py-4 sm:px-6">
      <Alert v-if="saveError" variant="destructive">
        <AlertDescription>{{ saveError }}</AlertDescription>
      </Alert>
      <DialogFooter class="flex-row flex-wrap items-center gap-2 sm:justify-start">
        <Button
          v-if="mode === 'edit'"
          class="min-h-11 px-3 text-destructive"
          type="button"
          variant="ghost"
          @click="deleteOpen = true"
        >
          Delete
        </Button>
        <Button
          v-else
          class="min-h-11 px-3"
          type="button"
          variant="ghost"
          @click="emit('changeType')"
        >
          Change type
        </Button>
        <span class="grow" />
        <Button
          :aria-disabled="sendTest.isPending.value ? 'true' : undefined"
          class="min-h-11 px-3.5 aria-disabled:opacity-60"
          type="button"
          variant="outline"
          @click="test"
        >
          Send test
        </Button>
        <Button
          :aria-disabled="persist.isPending.value ? 'true' : undefined"
          class="min-h-11 px-4 aria-disabled:opacity-60"
          type="submit"
        >
          Save
        </Button>
      </DialogFooter>
    </div>

    <ConfirmDialog
      v-if="mode === 'edit'"
      v-model:open="deleteOpen"
      confirm-label="Delete notification"
      description="Messages stop going there, and this cannot be undone."
      pending-label="Deleting…"
      :pending="remove.isPending.value"
      :title="`Delete ${initial.name}?`"
      @confirm="remove.mutate()"
    />
  </form>
</template>

<script lang="ts" setup>
import { computed, nextTick, onMounted, reactive, ref, useId, useTemplateRef } from "vue";
import { CheckIcon, MinusIcon } from "@lucide/vue";
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import type { Notification, NotificationEvent } from "@/types/Notification";
import { focusElement } from "@/lib/focus";
import { APIClient } from "@/api/APIClient";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { DialogFooter } from "@/components/ui/dialog";
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldError,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import SecretInput from "@/components/common/SecretInput.vue";
import { describeDeliveryError } from "./deliveryError";
import {
  EVENTS,
  fieldsFor,
  sentenceCase,
  toNotification,
  validateDraft,
  type Draft,
  type DraftErrors,
  type FieldKey,
  type FieldSpec,
} from "./notificationModel";

type InputKey = "name" | FieldKey;
type ErrorKey = InputKey | "events";

const NOTIFICATIONS_KEY = ["notifications"] as const;

const props = defineProps<{ initial: Draft; mode: "create" | "edit" }>();
const emit = defineEmits<{ done: []; deleted: []; changeType: [] }>();

const idPrefix = useId();
const queryClient = useQueryClient();
const nameInput = useTemplateRef<InstanceType<typeof Input>>("nameInput");
const eventList = useTemplateRef<InstanceType<typeof FieldSet>>("eventList");
const formElement = useTemplateRef<HTMLFormElement>("formElement");
const draft = reactive<Draft>({ ...props.initial, events: [...props.initial.events] });
const attempted = ref(false);
const saveError = ref("");
const deleteOpen = ref(false);

const fields = computed(() => fieldsFor(draft.type));
const errors = computed<DraftErrors>(() => (attempted.value ? validateDraft(draft) : {}));

const inputId = (key: InputKey) => `${idPrefix}-${key}`;
const errorId = (key: ErrorKey) => `${idPrefix}-${key}-error`;
const helpId = (key: InputKey) => `${idPrefix}-${key}-help`;
const eventId = (event: NotificationEvent) => `${idPrefix}-event-${event}`;

const allEventsId = `${idPrefix}-event-all`;
const quietId = `${idPrefix}-quiet`;
const quietHintId = `${idPrefix}-quiet-help`;

const allEvents = computed(() => {
  if (draft.events.length === 0) return false;
  return EVENTS.every((event) => draft.events.includes(event.value)) ? true : "indeterminate";
});

const setAllEvents = (checked: boolean) => {
  draft.events = checked ? EVENTS.map((event) => event.value) : [];
  lastEventIndex = null;
};

let shiftHeld = false;
let lastEventIndex: number | null = null;

const noteShift = (click: MouseEvent) => {
  shiftHeld = shiftHeld || click.shiftKey;
};

const setEvent = (index: number, checked: boolean) => {
  const from = shiftHeld && lastEventIndex !== null ? lastEventIndex : index;
  const range = EVENTS.slice(Math.min(from, index), Math.max(from, index) + 1).map((event) => event.value);
  const others = draft.events.filter((chosen) => !range.includes(chosen));
  draft.events = checked ? [...others, ...range] : others;
  shiftHeld = false;
  lastEventIndex = index;
};

const firstEventBox = (): Element | null => {
  const fieldset: unknown = eventList.value?.$el;
  return fieldset instanceof HTMLElement ? fieldset.querySelector("[role='checkbox']") : null;
};

const describedBy = (key: InputKey, field?: FieldSpec): string | undefined => {
  const ids = [field?.help ? helpId(key) : "", errors.value[key] ? errorId(key) : ""].filter(Boolean);
  return ids.length ? ids.join(" ") : undefined;
};

const focusFirstInvalid = (current: DraftErrors) => {
  const order: InputKey[] = ["name", ...fields.value.map((field) => field.key)];
  const invalid = order.find((key) => current[key]);
  if (invalid === "name") {
    focusElement(nameInput.value?.$el);
  } else if (invalid) {
    focusElement(formElement.value?.querySelector(`[id="${inputId(invalid)}"]`));
  } else if (current.events) {
    focusElement(firstEventBox());
  }
};

const readyToSend = async (): Promise<boolean> => {
  attempted.value = true;
  const current = validateDraft(draft);
  if (Object.keys(current).length === 0) return true;
  await nextTick();
  focusFirstInvalid(current);
  return false;
};

const persist = useMutation({
  mutationFn: (notification: Notification) =>
    props.mode === "edit"
      ? APIClient.notifications.update(notification)
      : APIClient.notifications.create(notification),
  onSuccess: (_result, notification) => {
    void queryClient.invalidateQueries({ queryKey: NOTIFICATIONS_KEY });
    toast.success(`${notification.name} saved`);
    emit("done");
  },
  onError: (_error, notification) => {
    saveError.value = `Could not save ${notification.name}. Try again.`;
  },
});

const sendTest = useMutation({
  mutationFn: (notification: Notification) => APIClient.notifications.test(notification),
  onSuccess: (_result, notification) => {
    toast.success(`Test sent to ${notification.name}`);
  },
  onError: (error) => {
    toast.error(describeDeliveryError(error));
  },
});

const remove = useMutation({
  mutationFn: () => APIClient.notifications.delete(props.initial.id),
  onSuccess: () => {
    void queryClient.invalidateQueries({ queryKey: NOTIFICATIONS_KEY });
    toast.success(`${props.initial.name} deleted`);
    emit("deleted");
    emit("done");
  },
  onError: () => {
    toast.error(`Could not delete ${props.initial.name}. Try again.`);
  },
  onSettled: () => {
    deleteOpen.value = false;
  },
});

const save = async () => {
  if (persist.isPending.value) return;
  saveError.value = "";
  if (await readyToSend()) persist.mutate(toNotification(draft));
};

const test = async () => {
  if (sendTest.isPending.value) return;
  if (await readyToSend()) sendTest.mutate(toNotification(draft));
};

onMounted(() => {
  focusElement(nameInput.value?.$el);
});
</script>
