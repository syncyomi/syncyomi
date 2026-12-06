<template>
  <AuthCard title="Create your account">
    <p class="-mt-2 text-muted-foreground">
      This is the only account on this server. You sign in with it to manage keys and settings.
    </p>
    <form class="flex flex-col gap-4" novalidate @submit.prevent="submit">
      <div class="flex flex-col gap-1.5">
        <Label :for="usernameId">Username</Label>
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
        <p v-if="errors.username" :id="errorId('username')" class="text-sm text-destructive">
          {{ errors.username }}
        </p>
      </div>
      <div class="flex flex-col gap-1.5">
        <Label :for="passwordId">Password</Label>
        <SecretInput
          :id="passwordId"
          ref="passwordInput"
          v-model="password"
          :aria-describedby="passwordDescribedBy"
          :aria-invalid="errors.password ? 'true' : undefined"
          autocomplete="new-password"
          :monospace="false"
          noun="password"
        />
        <PasswordStrengthMeter v-if="password" :id="strengthId" :password="password" />
        <span v-else :id="lengthHintId" class="text-[13px] text-muted-foreground">{{ LENGTH_HINT }}</span>
        <p v-if="errors.password" :id="errorId('password')" class="text-sm text-destructive">
          {{ errors.password }}
        </p>
      </div>
      <div class="flex flex-col gap-1.5">
        <Label :for="repeatId">Repeat password</Label>
        <SecretInput
          :id="repeatId"
          ref="repeatInput"
          v-model="repeat"
          :aria-describedby="errors.repeat ? errorId('repeat') : undefined"
          :aria-invalid="errors.repeat ? 'true' : undefined"
          autocomplete="new-password"
          :monospace="false"
          noun="repeated password"
        />
        <p v-if="errors.repeat" :id="errorId('repeat')" class="text-sm text-destructive">
          {{ errors.repeat }}
        </p>
      </div>

      <p v-if="message" class="text-sm text-destructive" role="alert">{{ message }}</p>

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
import { LENGTH_HINT, confirmationProblem, newPasswordProblem } from "@/domain/passwordRules";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import PasswordStrengthMeter from "@/components/common/PasswordStrengthMeter.vue";
import SecretInput from "@/components/common/SecretInput.vue";
import AuthCard from "./AuthCard.vue";
import { onboardErrorMessage } from "./onboardError";

type FieldKey = "username" | "password" | "repeat";

const router = useRouter();
const authStore = useAuthStore();
const idPrefix = useId();
const usernameId = useId();
const passwordId = useId();
const repeatId = useId();
const strengthId = useId();
const lengthHintId = useId();
const usernameInput = useTemplateRef<InstanceType<typeof Input>>("usernameInput");
const passwordInput = useTemplateRef<InstanceType<typeof SecretInput>>("passwordInput");
const repeatInput = useTemplateRef<InstanceType<typeof SecretInput>>("repeatInput");

const username = ref("");
const password = ref("");
const repeat = ref("");
const attempted = ref(false);
const message = ref("");

const problems = (): Partial<Record<FieldKey, string>> => {
  const found: Partial<Record<FieldKey, string>> = {};
  if (!username.value.trim()) found.username = "Choose a username.";
  const passwordProblem = newPasswordProblem(password.value);
  if (passwordProblem) found.password = passwordProblem;
  const repeatProblem = confirmationProblem(repeat.value, password.value);
  if (repeatProblem) found.repeat = repeatProblem;
  return found;
};

const errors = computed(() => (attempted.value ? problems() : {}));
const errorId = (key: FieldKey) => `${idPrefix}-${key}-error`;

const passwordDescribedBy = computed(() =>
  [errors.value.password ? errorId("password") : "", password.value ? strengthId : lengthHintId]
    .filter(Boolean)
    .join(" "),
);

const mutation = useMutation({
  mutationFn: (values: { username: string; password: string }) =>
    APIClient.auth.onboard(values.username, values.password),
  onSuccess: async (_, values) => {
    authStore.login(values.username);
    await APIClient.auth.login(values.username, values.password);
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
  mutation.mutate({ username: username.value.trim(), password: password.value });
};
</script>
