<template>
  <section
    :aria-labelledby="headingId"
    class="flex flex-col rounded-lg border border-border bg-card text-card-foreground"
  >
    <div class="px-4 pt-4 pb-3 sm:px-5">
      <h2 :id="headingId" class="text-base font-semibold">Password</h2>
      <p class="mt-0.5 text-[13px] text-muted-foreground">
        Signed in as {{ username }}. Changing it signs out your other browsers.
      </p>
    </div>

    <form
      class="flex flex-col gap-4 border-t border-border px-4 py-4 sm:px-5"
      novalidate
      @submit.prevent="submit"
    >
      <input
        aria-hidden="true"
        autocomplete="username"
        class="sr-only"
        readonly
        tabindex="-1"
        type="text"
        :value="username"
      />

      <div class="flex max-w-md flex-col gap-1.5">
        <Label :for="currentId">Current password</Label>
        <SecretInput
          :id="currentId"
          ref="currentInput"
          v-model="values.current"
          :aria-describedby="errors.current ? currentErrorId : undefined"
          :aria-invalid="errors.current ? 'true' : undefined"
          autocomplete="current-password"
          :monospace="false"
          noun="current password"
        />
        <p v-if="errors.current" :id="currentErrorId" class="text-sm text-destructive">
          {{ errors.current }}
        </p>
      </div>

      <NewPasswordField
        ref="nextInput"
        v-model="values.next"
        class="max-w-md"
        :error="errors.next"
        label="New password"
        noun="new password"
      />

      <div class="flex max-w-md flex-col gap-1.5">
        <Label :for="confirmId">Repeat new password</Label>
        <SecretInput
          :id="confirmId"
          ref="confirmInput"
          v-model="values.confirm"
          :aria-describedby="errors.confirm ? confirmErrorId : undefined"
          :aria-invalid="errors.confirm ? 'true' : undefined"
          autocomplete="new-password"
          :monospace="false"
          noun="repeated password"
          v-bind="NEW_PASSWORD_ATTRS"
        />
        <p v-if="errors.confirm" :id="confirmErrorId" class="text-sm text-destructive">
          {{ errors.confirm }}
        </p>
      </div>

      <div v-if="hasPasskeys" class="flex max-w-md flex-col gap-1">
        <label class="flex min-h-11 cursor-pointer items-center gap-3 text-sm">
          <input
            v-model="revokePasskeys"
            :aria-describedby="revokeHintId"
            class="size-4 shrink-0 accent-primary"
            name="revoke-passkeys"
            type="checkbox"
          />
          Also remove my passkeys
        </label>
        <span :id="revokeHintId" class="text-[13px] text-muted-foreground">
          Tick this if you changed the password because someone else may have had access. Passkeys
          are kept otherwise.
        </span>
      </div>

      <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
        <Button
          :aria-disabled="mutation.isPending.value ? 'true' : undefined"
          class="min-h-11 px-4 aria-disabled:opacity-60"
          type="submit"
        >
          {{ mutation.isPending.value ? "Changing password…" : "Change password" }}
        </Button>
        <p class="max-w-md text-sm text-green-700 dark:text-green-300" role="status">{{
          status?.kind === "success" ? status.message : ""
        }}</p>
        <p v-if="status?.kind === 'error'" class="max-w-md text-sm text-destructive" role="alert">
          {{ status.message }}
        </p>
      </div>
    </form>
  </section>
</template>

<script lang="ts" setup>
import { computed, reactive, ref, useId, useTemplateRef } from "vue";
import { useMutation, useQuery, useQueryClient } from "@tanstack/vue-query";
import { APIClient } from "@/api/APIClient";
import { PASSKEYS_KEY, capabilitiesQuery, passkeysQuery } from "@/api/passkeyQueries";
import { useAuthStore } from "@/store/auth/authStore";
import { NEW_PASSWORD_ATTRS, confirmationProblem, newPasswordProblem } from "@/domain/passwordRules";
import { savePasswordToBrowser } from "@/utils/passwordCredential";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import NewPasswordField from "@/components/common/NewPasswordField.vue";
import SecretInput from "@/components/common/SecretInput.vue";
import { settingsErrorMessage } from "./settingsError";

type FieldKey = "current" | "next" | "confirm";

interface Status {
  readonly kind: "success" | "error";
  readonly message: string;
}

const FIELD_ORDER: readonly FieldKey[] = ["current", "next", "confirm"];

const TEXT = {
  success: "Password changed. Every other signed in browser has been signed out.",
  successRevoked:
    "Password changed and passkeys removed. Every other signed in browser has been signed out.",
  failed: "Could not change the password. Try again.",
};

const headingId = useId();
const currentId = useId();
const currentErrorId = useId();
const confirmId = useId();
const confirmErrorId = useId();
const revokeHintId = useId();
const queryClient = useQueryClient();
const authStore = useAuthStore();
const username = computed(() => authStore.loggedInUser);

const values = reactive<Record<FieldKey, string>>({ current: "", next: "", confirm: "" });
const inputs = {
  current: useTemplateRef<InstanceType<typeof SecretInput>>("currentInput"),
  next: useTemplateRef<InstanceType<typeof NewPasswordField>>("nextInput"),
  confirm: useTemplateRef<InstanceType<typeof SecretInput>>("confirmInput"),
} satisfies Record<FieldKey, unknown>;
const attempted = ref(false);
const status = ref<Status | null>(null);
const revokePasskeys = ref(false);

const capabilities = useQuery(capabilitiesQuery);
const passkeyList = useQuery({
  ...passkeysQuery,
  enabled: computed(() => capabilities.data.value?.passkeys === true),
});
const hasPasskeys = computed(() => (passkeyList.data.value?.length ?? 0) > 0);

const problems = (): Partial<Record<FieldKey, string>> => {
  const found: Partial<Record<FieldKey, string>> = {};
  if (!values.current) found.current = "Enter your current password.";
  const next = newPasswordProblem(values.next, values.current || undefined);
  if (next) found.next = next;
  const confirm = confirmationProblem(values.confirm, values.next);
  if (confirm) found.confirm = confirm;
  return found;
};

const errors = computed(() => (attempted.value ? problems() : {}));

const clearPasswords = () => {
  for (const key of FIELD_ORDER) {
    values[key] = "";
    inputs[key].value?.hide();
  }
  attempted.value = false;
};

const mutation = useMutation({
  gcTime: 0,
  mutationFn: (request: { current: string; next: string; revokePasskeys: boolean }) =>
    APIClient.auth.changePassword(request.current, request.next, request.revokePasskeys),
  onSuccess: async (_, request) => {
    void savePasswordToBrowser(username.value, request.next);
    clearPasswords();
    revokePasskeys.value = false;
    status.value = {
      kind: "success",
      message: request.revokePasskeys ? TEXT.successRevoked : TEXT.success,
    };
    if (request.revokePasskeys) await queryClient.invalidateQueries({ queryKey: PASSKEYS_KEY });
  },
  onError: (error) => {
    status.value = { kind: "error", message: settingsErrorMessage(error, TEXT.failed) };
  },
});

const submit = () => {
  if (mutation.isPending.value) return;
  status.value = null;
  attempted.value = true;
  const found = problems();
  const invalid = FIELD_ORDER.find((key) => found[key]);
  if (invalid) {
    inputs[invalid].value?.focus();
    return;
  }
  mutation.mutate({
    current: values.current,
    next: values.next,
    revokePasskeys: hasPasskeys.value && revokePasskeys.value,
  });
};
</script>
