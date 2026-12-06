<template>
  <Field :data-invalid="error ? 'true' : undefined">
    <FieldLabel :for="inputId">{{ label }}</FieldLabel>
    <SecretInput
      :id="inputId"
      ref="input"
      v-model="model"
      v-bind="NEW_PASSWORD_ATTRS"
      :aria-describedby="describedBy"
      :aria-invalid="error ? 'true' : undefined"
      autocomplete="new-password"
      :monospace="false"
      :noun="noun"
    />
    <PasswordStrengthMeter v-if="model" :id="strengthId" :password="model" />
    <FieldDescription v-else :id="hintId">{{ LENGTH_HINT }}</FieldDescription>
    <FieldError v-if="error" :id="errorId" role="none">{{ error }}</FieldError>
  </Field>
</template>

<script lang="ts" setup>
import { computed, useId, useTemplateRef } from "vue";
import { LENGTH_HINT, NEW_PASSWORD_ATTRS } from "@/domain/passwordRules";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field";
import PasswordStrengthMeter from "./PasswordStrengthMeter.vue";
import SecretInput from "./SecretInput.vue";

const props = defineProps<{ label: string; noun: string; error?: string | undefined }>();
const model = defineModel<string>({ required: true });

const inputId = useId();
const strengthId = useId();
const hintId = useId();
const errorId = useId();
const input = useTemplateRef<InstanceType<typeof SecretInput>>("input");

const describedBy = computed(() =>
  [props.error ? errorId : "", model.value ? strengthId : hintId].filter(Boolean).join(" "),
);

defineExpose({
  focus: () => input.value?.focus() ?? false,
  hide: () => input.value?.hide(),
});
</script>
