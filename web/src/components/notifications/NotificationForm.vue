<template>
  <form class="grid gap-5" novalidate @submit.prevent="save">
    <div class="grid gap-2">
      <Label :for="inputId('name')">Name</Label>
      <Input
        :id="inputId('name')"
        v-model="draft.name"
        :aria-describedby="describedBy('name')"
        :aria-invalid="errors.name ? 'true' : undefined"
        autocomplete="off"
        class="h-11"
      />
      <p v-if="errors.name" :id="errorId('name')" class="text-sm text-destructive">{{ errors.name }}</p>
    </div>

    <div v-for="field in fields" :key="field.key" class="grid gap-2">
      <Label :for="inputId(field.key)">{{ field.label }}</Label>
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
      <p v-if="field.help" :id="helpId(field.key)" class="text-[13px] text-muted-foreground">
        {{ field.help }}
      </p>
      <p v-if="errors[field.key]" :id="errorId(field.key)" class="text-sm text-destructive">
        {{ errors[field.key] }}
      </p>
    </div>

    <fieldset class="grid">
      <legend class="mb-1 text-sm font-medium">Sends when</legend>
      <label
        v-for="event in EVENTS"
        :key="event.value"
        class="flex min-h-11 cursor-pointer items-center gap-3 text-sm"
      >
        <input
          v-model="draft.events"
          class="size-4 shrink-0 accent-primary"
          type="checkbox"
          :value="event.value"
        />
        <span>{{ sentenceCase(event.phrase) }}</span>
      </label>
    </fieldset>

    <p v-if="saveError" class="text-sm text-destructive" role="alert">{{ saveError }}</p>

    <div class="flex flex-wrap items-center gap-2">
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
        class="min-h-11 px-3.5"
        :disabled="sendTest.isPending.value"
        type="button"
        variant="outline"
        @click="test"
      >
        Send a test
      </Button>
      <Button class="min-h-11 px-4" :disabled="persist.isPending.value" type="submit">Save</Button>
    </div>

    <AlertDialog v-if="mode === 'edit'" v-model:open="deleteOpen">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle class="break-words">Delete {{ initial.name }}?</AlertDialogTitle>
          <AlertDialogDescription>
            SyncYomi stops sending messages there. This cannot be undone.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel class="min-h-11">Cancel</AlertDialogCancel>
          <AlertDialogAction
            :class="cn(buttonVariants({ variant: 'destructive' }), 'min-h-11')"
            @click="remove.mutate()"
          >
            Delete notification
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </form>
</template>

<script lang="ts" setup>
import { computed, nextTick, reactive, ref, useId } from "vue";
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { cn } from "@/lib/utils";
import { APIClient } from "@/api/APIClient";
import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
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
import SecretInput from "./SecretInput.vue";
import {
  EVENTS,
  describeDeliveryError,
  fieldsFor,
  toNotification,
  typeLabel,
  validateDraft,
  type Draft,
  type DraftErrors,
  type FieldKey,
  type FieldSpec,
} from "./notificationModel";

type InputKey = "name" | FieldKey;

const NOTIFICATIONS_KEY = ["notifications"] as const;

const props = defineProps<{ initial: Draft; mode: "create" | "edit" }>();
const emit = defineEmits<{ done: []; changeType: [] }>();

const idPrefix = useId();
const queryClient = useQueryClient();
const draft = reactive<Draft>({ ...props.initial, events: [...props.initial.events] });
const attempted = ref(false);
const saveError = ref("");
const deleteOpen = ref(false);

const fields = computed(() => fieldsFor(draft.type));
const errors = computed<DraftErrors>(() => (attempted.value ? validateDraft(draft) : {}));

const inputId = (key: InputKey) => `${idPrefix}-${key}`;
const errorId = (key: InputKey) => `${idPrefix}-${key}-error`;
const helpId = (key: InputKey) => `${idPrefix}-${key}-help`;

const describedBy = (key: InputKey, field?: FieldSpec): string | undefined => {
  const ids = [field?.help ? helpId(key) : "", errors.value[key] ? errorId(key) : ""].filter(Boolean);
  return ids.length ? ids.join(" ") : undefined;
};

const sentenceCase = (phrase: string) => phrase.charAt(0).toUpperCase() + phrase.slice(1);

const firstInvalid = (): InputKey | undefined => {
  const current = validateDraft(draft);
  const order: InputKey[] = ["name", ...fields.value.map((field) => field.key)];
  return order.find((key) => current[key]);
};

const readyToSend = async (): Promise<boolean> => {
  attempted.value = true;
  const invalid = firstInvalid();
  if (!invalid) return true;
  await nextTick();
  document.getElementById(inputId(invalid))?.focus();
  return false;
};

const persist = useMutation({
  mutationFn: (notification: ReturnType<typeof toNotification>) =>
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
  mutationFn: (notification: ReturnType<typeof toNotification>) =>
    APIClient.notifications.test(notification),
  onSuccess: (_result, notification) => {
    toast.success(`Test messages sent to ${notification.name}. Check ${typeLabel(notification.type)}.`);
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
    emit("done");
  },
  onError: () => {
    toast.error(`Could not delete ${props.initial.name}. Try again.`);
  },
});

const save = async () => {
  saveError.value = "";
  if (await readyToSend()) persist.mutate(toNotification(draft));
};

const test = async () => {
  if (await readyToSend()) sendTest.mutate(toNotification(draft));
};
</script>
