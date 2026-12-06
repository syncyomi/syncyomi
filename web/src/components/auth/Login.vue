<template>
  <AuthCard title="Sign in">
    <template v-if="passkeysEnabled">
      <Button
        :aria-disabled="passkeyMutation.isPending.value ? 'true' : undefined"
        class="min-h-11 w-full aria-disabled:opacity-60"
        type="button"
        variant="outline"
        @click="signInWithPasskeyOnce"
      >
        <KeyRoundIcon aria-hidden="true" />
        {{ passkeyMutation.isPending.value ? "Waiting for the passkey…" : "Use a passkey" }}
      </Button>
      <div aria-hidden="true" class="flex items-center gap-3 text-[13px] text-muted-foreground">
        <span class="h-px flex-1 bg-border" />
        or with your password
        <span class="h-px flex-1 bg-border" />
      </div>
    </template>

    <form class="flex flex-col gap-4" novalidate @submit.prevent="submit">
      <div class="flex flex-col gap-1.5">
        <Label :for="usernameId">Username</Label>
        <Input
          :id="usernameId"
          ref="usernameInput"
          v-model="username"
          :aria-describedby="usernameError ? usernameErrorId : undefined"
          :aria-invalid="usernameError ? 'true' : undefined"
          autocapitalize="none"
          autocomplete="username"
          class="h-11"
          spellcheck="false"
        />
        <p v-if="usernameError" :id="usernameErrorId" class="text-sm text-destructive">{{ usernameError }}</p>
      </div>
      <div class="flex flex-col gap-1.5">
        <Label :for="passwordId">Password</Label>
        <SecretInput
          :id="passwordId"
          ref="passwordInput"
          v-model="password"
          :aria-describedby="passwordError ? passwordErrorId : undefined"
          :aria-invalid="passwordError ? 'true' : undefined"
          autocomplete="current-password"
          :monospace="false"
          noun="password"
        />
        <p v-if="passwordError" :id="passwordErrorId" class="text-sm text-destructive">{{ passwordError }}</p>
      </div>

      <p v-if="message" class="text-sm text-destructive" role="alert">{{ message }}</p>

      <Button
        :aria-disabled="mutation.isPending.value ? 'true' : undefined"
        class="min-h-11 w-full aria-disabled:opacity-60"
        type="submit"
      >
        {{ mutation.isPending.value ? "Signing in…" : "Sign in" }}
      </Button>
    </form>

    <p class="text-[13px] text-muted-foreground">
      Forgot the password? Run <span class="font-mono whitespace-nowrap text-foreground">syncyomi reset-password</span>
      on the server.
    </p>
  </AuthCard>
</template>

<script lang="ts" setup>
import { computed, nextTick, onMounted, ref, useId, useTemplateRef } from "vue";
import { useRouter } from "vue-router";
import { useMutation } from "@tanstack/vue-query";
import { KeyRoundIcon } from "@lucide/vue";
import { APIClient } from "@/api/APIClient";
import { focusElement } from "@/lib/focus";
import { useAuthStore } from "@/store/auth/authStore";
import { passkeysAvailable, signInWithPasskey } from "@/utils/passkeys";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import SecretInput from "@/components/common/SecretInput.vue";
import AuthCard from "./AuthCard.vue";
import { loginErrorMessage, passkeyErrorMessage } from "./loginError";

const router = useRouter();
const store = useAuthStore();
const usernameId = useId();
const usernameErrorId = useId();
const passwordId = useId();
const passwordErrorId = useId();
const usernameInput = useTemplateRef<InstanceType<typeof Input>>("usernameInput");
const passwordInput = useTemplateRef<InstanceType<typeof SecretInput>>("passwordInput");

const username = ref("");
const password = ref("");
const attempted = ref(false);
const message = ref("");
const passkeysEnabled = ref(false);

const usernameError = computed(() => (attempted.value && !username.value.trim() ? "Enter your username." : ""));
const passwordError = computed(() => (attempted.value && !password.value ? "Enter your password." : ""));

const mutation = useMutation({
  gcTime: 0,
  mutationFn: (values: { username: string; password: string }) =>
    APIClient.auth.login(values.username, values.password),
  onSuccess: async (_, values) => {
    store.login(values.username);
    await router.push("/");
  },
  onError: (error) => {
    message.value = loginErrorMessage(error);
    passwordInput.value?.select();
  },
});

const passkeyMutation = useMutation({
  mutationFn: signInWithPasskey,
  onSuccess: async (signedInUser: string) => {
    store.login(signedInUser);
    await router.push("/");
  },
  onError: (error) => {
    message.value = passkeyErrorMessage(error);
  },
});

const signInWithPasskeyOnce = () => {
  if (passkeyMutation.isPending.value) return;
  message.value = "";
  passkeyMutation.mutate();
};

const submit = async () => {
  if (mutation.isPending.value) return;
  message.value = "";
  attempted.value = true;
  await nextTick();
  if (usernameError.value) {
    focusElement(usernameInput.value?.$el);
    return;
  }
  if (passwordError.value) {
    passwordInput.value?.focus();
    return;
  }
  mutation.mutate({ username: username.value, password: password.value });
};

onMounted(async () => {
  try {
    if (await APIClient.auth.canOnboard()) {
      await router.push({ name: "Onboard" });
      return;
    }
  } catch (error) {
    console.error("Error checking onboarding availability:", error);
  }

  try {
    const { passkeys } = await APIClient.auth.capabilities();
    passkeysEnabled.value = passkeys && passkeysAvailable();
  } catch (error) {
    console.error("Error checking sign-in methods:", error);
  }
});
</script>
