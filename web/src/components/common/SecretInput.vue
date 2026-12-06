<template>
  <InputGroup>
    <InputGroupInput
      v-bind="$attrs"
      ref="input"
      v-model="model"
      :autocomplete="autocomplete"
      :class="cn('h-11', monospace && 'font-mono')"
      spellcheck="false"
      :type="revealed ? 'text' : 'password'"
    />
    <InputGroupAddon align="inline-end">
      <InputGroupButton
        :aria-label="`${revealed ? 'Hide' : 'Show'} ${noun}`"
        class="min-w-16!"
        size="sm"
        type="button"
        @click="revealed = !revealed"
      >
        {{ revealed ? "Hide" : "Show" }}
      </InputGroupButton>
    </InputGroupAddon>
  </InputGroup>
</template>

<script lang="ts" setup>
import { ref, useTemplateRef } from "vue";
import { cn } from "@/lib/utils";
import { focusElement } from "@/lib/focus";
import { InputGroup, InputGroupAddon, InputGroupButton, InputGroupInput } from "@/components/ui/input-group";

defineOptions({ inheritAttrs: false });
withDefaults(
  defineProps<{ noun: string; autocomplete?: string; monospace?: boolean }>(),
  { autocomplete: "new-password", monospace: true },
);
const model = defineModel<string>({ required: true });

const input = useTemplateRef<InstanceType<typeof InputGroupInput>>("input");
const revealed = ref(false);

defineExpose({
  focus: () => focusElement(input.value?.$el),
  select: () => {
    const element = input.value?.$el;
    if (!(element instanceof HTMLInputElement) || !focusElement(element)) return;
    element.select();
  },
  hide: () => {
    revealed.value = false;
  },
});
</script>
