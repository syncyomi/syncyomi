<template>
  <div class="flex gap-2">
    <Input
      v-bind="$attrs"
      ref="input"
      v-model="model"
      :autocomplete="autocomplete"
      :class="cn('h-11 min-w-0 flex-1', monospace && 'font-mono')"
      spellcheck="false"
      :type="revealed ? 'text' : 'password'"
    />
    <Button
      :aria-label="`${revealed ? 'Hide' : 'Show'} ${noun}`"
      class="min-h-11 min-w-16 shrink-0 px-3"
      type="button"
      variant="outline"
      @click="revealed = !revealed"
    >
      {{ revealed ? "Hide" : "Show" }}
    </Button>
  </div>
</template>

<script lang="ts" setup>
import { ref, useTemplateRef } from "vue";
import { cn } from "@/lib/utils";
import { focusElement } from "@/lib/focus";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

defineOptions({ inheritAttrs: false });
withDefaults(
  defineProps<{ noun: string; autocomplete?: string; monospace?: boolean }>(),
  { autocomplete: "new-password", monospace: true },
);
const model = defineModel<string>({ required: true });

const input = useTemplateRef<InstanceType<typeof Input>>("input");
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
