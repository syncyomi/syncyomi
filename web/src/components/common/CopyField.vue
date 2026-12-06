<template>
  <InputGroup>
    <code class="min-w-0 flex-1 px-3 py-2.5 font-mono text-[0.8125rem] wrap-anywhere text-foreground">
      <slot>{{ value }}</slot>
    </code>
    <InputGroupAddon align="inline-end">
      <slot name="actions" />
      <CopyButton :subject="subject" :value="value" variant="ghost" />
    </InputGroupAddon>
  </InputGroup>
</template>

<script lang="ts" setup>
import { InputGroup, InputGroupAddon } from "@/components/ui/input-group";
import CopyButton from "./CopyButton.vue";

defineProps<{ value: string; subject: string }>();
</script>
