<template>
  <div class="flex gap-2">
    <Input
      v-bind="$attrs"
      v-model="model"
      autocomplete="new-password"
      class="h-11 min-w-0 flex-1 font-mono"
      spellcheck="false"
      :type="revealed ? 'text' : 'password'"
    />
    <Button
      :aria-label="`${revealed ? 'Hide' : 'Show'} ${noun}`"
      class="min-h-11 shrink-0 px-3"
      type="button"
      variant="outline"
      @click="revealed = !revealed"
    >
      {{ revealed ? "Hide" : "Show" }}
    </Button>
  </div>
</template>

<script lang="ts" setup>
import { ref } from "vue";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

defineOptions({ inheritAttrs: false });
defineProps<{ noun: string }>();
const model = defineModel<string>({ required: true });

const revealed = ref(false);
</script>
