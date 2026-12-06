<template>
  <AuthCard
    description="This is the only account on this server. You sign in with it to manage keys and settings."
    title="Create your account"
  >
    <form class="flex flex-col gap-4" novalidate @submit.prevent="submit">
      <Field :data-invalid="errors.username ? 'true' : undefined">
        <FieldLabel :for="usernameId">Username</FieldLabel>
        <Input
          :id="usernameId"
          ref="usernameInput"
          v-model="username"
          :aria-describedby="errors.username ? errorId('username') : undefined"
          :aria-invalid="errors.username ? 'true' : undefined"
          autocapitalize="none"
          autocomplete="username"
          class="h-11"
          spellcheck="false"
        />
        <FieldError v-if="errors.username" :id="errorId('username')" role="none">
          {{ errors.username }}
        </FieldError>
      </Field>
      <NewPasswordField
        ref="passwordInput"
        v-model="password"
        :error="errors.password"
        label="Password"
        noun="password"
      />
      <Field :data-invalid="errors.repeat ? 'true' : undefined">
        <FieldLabel :for="repeatId">Repeat password</FieldLabel>
        <SecretInput
          :id="repeatId"
          ref="repeatInput"
          v-model="repeat"
          :aria-describedby="errors.repeat ? errorId('repeat') : undefined"
          :aria-invalid="errors.repeat ? 'true' : undefined"
          autocomplete="new-password"
          :monospace="false"
          noun="repeated password"
          v-bind="NEW_PASSWORD_ATTRS"
        />
        <FieldError v-if="errors.repeat" :id="errorId('repeat')" role="none">
          {{ errors.repeat }}
        </FieldError>
      </Field>

      <Alert v-if="message" variant="destructive">
        <AlertDescription>{{ message }}</AlertDescription>
      </Alert>

      <Button
        :aria-disabled="mutation.isPending.value ? 'true' : undefined"
        class="min-h-11 w-full aria-disabled:opacity-60"
        type="submit"
      >
        {{ mutation.isPending.value ? "Creating account…" : "Create account" }}
      </Button>
    </form>
  </AuthCard>
</template>

<script lang="ts" setup>
import { computed, nextTick, ref, useId, useTemplateRef } from "vue";
import { useRouter } from "vue-router";
import { useMutation } from "@tanstack/vue-query";
import { APIClient } from "@/api/APIClient";
import { focusElement } from "@/lib/focus";
import { useAuthStore } from "@/store/auth/authStore";
import { NEW_PASSWORD_ATTRS, confirmationProblem, newPasswordProblem } from "@/domain/passwordRules";
import { savePasswordToBrowser } from "@/utils/passwordCredential";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import NewPasswordField from "@/components/common/NewPasswordField.vue";
import SecretInput from "@/components/common/SecretInput.vue";
import AuthCard from "./AuthCard.vue";
import { onboardErrorMessage } from "./onboardError";

type FieldKey = "username" | "password" | "repeat";

const SURROUNDING_SPACE = "Remove the space at the start or end of the username.";

const router = useRouter();
const authStore = useAuthStore();
const idPrefix = useId();
const usernameId = useId();
const repeatId = useId();
const usernameInput = useTemplateRef<InstanceType<typeof Input>>("usernameInput");
const passwordInput = useTemplateRef<InstanceType<typeof NewPasswordField>>("passwordInput");
const repeatInput = useTemplateRef<InstanceType<typeof SecretInput>>("repeatInput");

const username = ref("");
const password = ref("");
const repeat = ref("");
const attempted = ref(false);
const message = ref("");

const problems = (): Partial<Record<FieldKey, string>> => {
  const found: Partial<Record<FieldKey, string>> = {};
  if (!username.value.trim()) found.username = "Choose a username.";
  else if (username.value !== username.value.trim()) found.username = SURROUNDING_SPACE;
  const passwordProblem = newPasswordProblem(password.value);
  if (passwordProblem) found.password = passwordProblem;
  const repeatProblem = confirmationProblem(repeat.value, password.value);
  if (repeatProblem) found.repeat = repeatProblem;
  return found;
};

const errors = computed(() => (attempted.value ? problems() : {}));
const errorId = (key: FieldKey) => `${idPrefix}-${key}-error`;

const mutation = useMutation({
  mutationFn: (values: { username: string; password: string }) =>
    APIClient.auth.onboard(values.username, values.password),
  onSuccess: async (_, values) => {
    authStore.login(values.username);
    await APIClient.auth.login(values.username, values.password);
    void savePasswordToBrowser(values.username, values.password);
    await router.push("/");
  },
  onError: (error) => {
    message.value = onboardErrorMessage(error);
  },
});

const submit = async () => {
  if (mutation.isPending.value) return;
  message.value = "";
  attempted.value = true;
  await nextTick();
  const found = problems();
  if (found.username) {
    focusElement(usernameInput.value?.$el);
    return;
  }
  if (found.password) {
    passwordInput.value?.focus();
    return;
  }
  if (found.repeat) {
    repeatInput.value?.focus();
    return;
  }
  mutation.mutate({ username: username.value, password: password.value });
};
</script>
