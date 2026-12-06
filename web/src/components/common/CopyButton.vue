<template>
  <div class="flex">
    <Button class="min-h-11 w-full px-3.5" type="button" :variant="variant" @click="copy">
      {{ copied ? "Copied" : label }}<span v-if="subject" class="sr-only">&nbsp;{{ subject }}</span>
    </Button>
    <span class="sr-only" role="status">{{ copied ? "Copied" : "" }}</span>
  </div>
</template>

<script lang="ts" setup>
import { onBeforeUnmount, ref } from "vue";
import { toast } from "vue-sonner";
import { Button, type ButtonVariants } from "@/components/ui/button";

const COPIED_FOR_MS = 2_000;

const props = withDefaults(
  defineProps<{
    value: string | (() => string);
    subject?: string;
    label?: string;
    plural?: boolean;
    successMessage?: string;
    variant?: ButtonVariants["variant"];
  }>(),
  { subject: "", label: "Copy", plural: false, successMessage: "", variant: "outline" },
);

const copied = ref(false);
let resetTimer: ReturnType<typeof setTimeout> | undefined;

const copy = async () => {
  const text = typeof props.value === "function" ? props.value() : props.value;
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    toast.error(
      `Could not copy. Select the ${props.subject || "text"} and copy ${props.plural ? "them" : "it"} by hand.`,
    );
    return;
  }
  if (props.successMessage) toast.success(props.successMessage);
  copied.value = true;
  clearTimeout(resetTimer);
  resetTimer = setTimeout(() => {
    copied.value = false;
  }, COPIED_FOR_MS);
};

onBeforeUnmount(() => clearTimeout(resetTimer));
</script>
