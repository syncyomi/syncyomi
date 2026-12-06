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

      <div v-for="field in FIELDS" :key="field.key" class="flex max-w-md flex-col gap-1.5">
        <Label :for="inputId(field.key)">{{ field.label }}</Label>
        <SecretInput
          :id="inputId(field.key)"
          :ref="(input) => rememberInput(field.key, input)"
          v-model="values[field.key]"
          :aria-describedby="describedBy(field.key)"
          :aria-invalid="errors[field.key] ? 'true' : undefined"
          :autocomplete="field.autocomplete"
          :monospace="false"
          :noun="field.noun"
        />
        <PasswordStrengthMeter
          v-if="field.key === 'next' && values.next"
          :id="strengthId"
          :password="values.next"
        />
        <span
          v-else-if="field.key === 'next'"
          :id="lengthHintId"
          class="text-[13px] text-muted-foreground"
        >{{ LENGTH_HINT }}</span>
        <p v-if="errors[field.key]" :id="errorId(field.key)" class="text-sm text-destructive">
          {{ errors[field.key] }}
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

      <p class="max-w-md text-sm text-green-700 dark:text-green-300" data-password-status role="status">{{
        status?.kind === "success" ? status.message : ""
      }}</p>
      <p v-if="status?.kind === 'error'" class="max-w-md text-sm text-destructive" data-password-status role="alert">
        {{ status.message }}
      </p>

      <div>
        <Button
          :aria-disabled="mutation.isPending.value ? 'true' : undefined"
          class="min-h-11 px-4 aria-disabled:opacity-60"
          type="submit"
        >
          {{ mutation.isPending.value ? "Changing password…" : "Change password" }}
        </Button>
      </div>
    </form>
  </section>
</template>

<script lang="ts" setup>
import { computed, reactive, ref, useId, type ComponentPublicInstance } from "vue";
import { useMutation, useQuery, useQueryClient } from "@tanstack/vue-query";
import { APIClient } from "@/api/APIClient";
import { PASSKEYS_KEY, capabilitiesQuery, passkeysQuery } from "@/api/passkeyQueries";
import { useAuthStore } from "@/store/auth/authStore";
import { LENGTH_HINT, confirmationProblem, newPasswordProblem } from "@/domain/passwordRules";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import PasswordStrengthMeter from "@/components/common/PasswordStrengthMeter.vue";
import SecretInput from "@/components/common/SecretInput.vue";
import { settingsErrorMessage } from "./settingsError";

type FieldKey = "current" | "next" | "confirm";
type SecretHandle = InstanceType<typeof SecretInput>;

interface Status {
  readonly kind: "success" | "error";
  readonly message: string;
}

const FIELDS: readonly { key: FieldKey; label: string; noun: string; autocomplete: string }[] = [
  { key: "current", label: "Current password", noun: "current password", autocomplete: "current-password" },
  { key: "next", label: "New password", noun: "new password", autocomplete: "new-password" },
  { key: "confirm", label: "Repeat new password", noun: "repeated password", autocomplete: "new-password" },
];

const TEXT = {
  success: "Password changed. Every other signed in browser has been signed out.",
  successRevoked:
    "Password changed and passkeys removed. Every other signed in browser has been signed out.",
  failed: "Could not change the password. Try again.",
};

const idPrefix = useId();
const headingId = useId();
const strengthId = useId();
const lengthHintId = useId();
const revokeHintId = useId();
const queryClient = useQueryClient();
const authStore = useAuthStore();
const username = computed(() => authStore.loggedInUser);

const values = reactive<Record<FieldKey, string>>({ current: "", next: "", confirm: "" });
const inputs = new Map<FieldKey, SecretHandle>();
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

const inputId = (key: FieldKey) => `${idPrefix}-${key}`;
const errorId = (key: FieldKey) => `${idPrefix}-${key}-error`;

const describedBy = (key: FieldKey): string | undefined => {
  const ids = [errors.value[key] ? errorId(key) : ""];
  if (key === "next") ids.push(values.next ? strengthId : lengthHintId);
  const joined = ids.filter(Boolean).join(" ");
  return joined || undefined;
};

const isSecretHandle = (value: unknown): value is SecretHandle =>
  typeof value === "object" && value !== null && "focus" in value && "hide" in value;

const rememberInput = (key: FieldKey, input: Element | ComponentPublicInstance | null) => {
  if (isSecretHandle(input)) inputs.set(key, input);
  else inputs.delete(key);
};

const clearPasswords = () => {
  for (const { key } of FIELDS) {
    values[key] = "";
    inputs.get(key)?.hide();
  }
  attempted.value = false;
};

const mutation = useMutation({
  gcTime: 0,
  mutationFn: (request: { current: string; next: string; revokePasskeys: boolean }) =>
    APIClient.auth.changePassword(request.current, request.next, request.revokePasskeys),
  onSuccess: async (_, request) => {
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
  const invalid = FIELDS.find(({ key }) => found[key]);
  if (invalid) {
    inputs.get(invalid.key)?.focus();
    return;
  }
  mutation.mutate({
    current: values.current,
    next: values.next,
    revokePasskeys: hasPasskeys.value && revokePasskeys.value,
  });
};
</script>
