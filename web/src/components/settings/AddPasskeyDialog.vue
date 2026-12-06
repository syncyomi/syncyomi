<template>
  <Dialog :open="open" @update:open="onOpenChange">
    <DialogContent
      class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-md"
      @close-auto-focus="emit('closeAutoFocus', $event)"
    >
      <form class="grid gap-4" novalidate @submit.prevent="submit">
        <DialogHeader>
          <DialogTitle>Add passkey</DialogTitle>
          <DialogDescription>
            Your browser asks you to create it next.
          </DialogDescription>
        </DialogHeader>
        <input
          aria-hidden="true"
          autocomplete="username"
          class="sr-only"
          readonly
          tabindex="-1"
          type="text"
          :value="username"
        />
        <Field :data-invalid="nameError ? 'true' : undefined">
          <FieldLabel :for="nameId">Name</FieldLabel>
          <Input
            :id="nameId"
            ref="nameInput"
            v-model="name"
            :aria-describedby="nameError ? nameErrorId : undefined"
            :aria-invalid="nameError ? 'true' : undefined"
            autocomplete="off"
            class="h-11"
            name="passkey-name"
            placeholder="Work laptop"
          />
          <FieldError v-if="nameError" :id="nameErrorId" role="none">{{ nameError }}</FieldError>
        </Field>
        <Field :data-invalid="passwordError ? 'true' : undefined">
          <FieldLabel :for="passwordId">Password</FieldLabel>
          <SecretInput
            :id="passwordId"
            ref="passwordInput"
            v-model="password"
            :aria-describedby="[passwordHintId, passwordError ? passwordErrorId : ''].filter(Boolean).join(' ')"
            :aria-invalid="passwordError ? 'true' : undefined"
            autocomplete="current-password"
            :monospace="false"
            noun="password"
          />
          <FieldDescription :id="passwordHintId">
            Confirms it is you.
          </FieldDescription>
          <FieldError v-if="passwordError" :id="passwordErrorId" role="none">
            {{ passwordError }}
          </FieldError>
        </Field>
        <Alert v-if="problem" variant="destructive">
          <AlertDescription>{{ problem }}</AlertDescription>
        </Alert>
        <DialogFooter>
          <DialogClose as-child>
            <Button
              :aria-disabled="adding.isPending.value ? 'true' : undefined"
              class="min-h-11 aria-disabled:opacity-60"
              type="button"
              variant="outline"
            >
              Cancel
            </Button>
          </DialogClose>
          <Button
            :aria-disabled="adding.isPending.value ? 'true' : undefined"
            class="min-h-11 aria-disabled:opacity-60"
            type="submit"
          >
            Add passkey
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>

<script lang="ts" setup>
import { computed, nextTick, ref, useId, useTemplateRef, watch } from "vue";
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { ApiError } from "@/api/ApiError";
import { PASSKEYS_KEY } from "@/api/passkeyQueries";
import { MAX_PASSKEY_NAME_LENGTH, passkeyNameLength } from "@/domain/passkeyPolicy";
import { focusElement } from "@/lib/focus";
import { useAuthStore } from "@/store/auth/authStore";
import { addPasskey } from "@/utils/passkeys";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import SecretInput from "@/components/common/SecretInput.vue";
import { settingsErrorMessage } from "./settingsError";

const ADD_FAILED = "Could not add the passkey. Try again.";
const WRONG_PASSWORD_STATUS = 403;

const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ added: []; closeAutoFocus: [event: Event] }>();

const nameId = useId();
const nameErrorId = useId();
const passwordId = useId();
const passwordHintId = useId();
const passwordErrorId = useId();
const queryClient = useQueryClient();
const authStore = useAuthStore();
const username = computed(() => authStore.loggedInUser);
const nameInput = useTemplateRef<InstanceType<typeof Input>>("nameInput");
const passwordInput = useTemplateRef<InstanceType<typeof SecretInput>>("passwordInput");

const name = ref("");
const password = ref("");
const attempted = ref(false);
const problem = ref("");

const nameError = computed(() => {
  if (!attempted.value) return "";
  if (!name.value.trim()) return "Enter a name.";
  return passkeyNameLength(name.value) > MAX_PASSKEY_NAME_LENGTH
    ? `Use at most ${MAX_PASSKEY_NAME_LENGTH} characters.`
    : "";
});
const passwordError = computed(() => (attempted.value && !password.value ? "Enter your password." : ""));

const reset = () => {
  name.value = "";
  password.value = "";
  attempted.value = false;
  problem.value = "";
};

watch(open, (isOpen) => {
  if (isOpen) reset();
});

const refreshList = () => queryClient.invalidateQueries({ queryKey: PASSKEYS_KEY });

const isWrongPassword = (error: unknown) =>
  error instanceof ApiError && error.status === WRONG_PASSWORD_STATUS;

const adding = useMutation({
  gcTime: 0,
  mutationFn: (request: { name: string; password: string }) => addPasskey(request.name, request.password),
  onSuccess: async () => {
    await refreshList();
    reset();
    open.value = false;
    emit("added");
  },
  onError: async (error) => {
    password.value = "";
    attempted.value = false;
    passwordInput.value?.hide();
    problem.value = settingsErrorMessage(error, ADD_FAILED);
    await nextTick();
    if (isWrongPassword(error)) passwordInput.value?.focus();
    else focusElement(nameInput.value?.$el);
    await refreshList();
  },
});

const onOpenChange = (next: boolean) => {
  if (!next && adding.isPending.value) return;
  open.value = next;
};

const submit = async () => {
  if (adding.isPending.value) return;
  problem.value = "";
  attempted.value = true;
  await nextTick();
  if (nameError.value) {
    focusElement(nameInput.value?.$el);
    return;
  }
  if (passwordError.value) {
    passwordInput.value?.focus();
    return;
  }
  adding.mutate({ name: name.value.trim(), password: password.value });
};
</script>
