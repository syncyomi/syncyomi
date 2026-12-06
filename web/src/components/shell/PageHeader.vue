<template>
  <Teleport :disabled="!titleTarget" :to="titleTarget">
    <h1 ref="titleElement" class="truncate text-base font-medium outline-none" tabindex="-1">
      {{ title }}
    </h1>
  </Teleport>
  <div class="flex flex-wrap items-center gap-x-4 gap-y-3">
    <p class="min-w-0 flex-[1_1_20rem] text-muted-foreground">{{ description }}</p>
    <slot name="actions" />
  </div>
</template>

<script lang="ts" setup>
import { computed, inject, useTemplateRef } from "vue";
import { focusElement } from "@/lib/focus";
import { PAGE_TITLE_TARGET } from "./pageTitle";

defineProps<{ title: string; description: string }>();

const headerBarSlot = inject(PAGE_TITLE_TARGET, null);
const titleTarget = computed(() => headerBarSlot?.value ?? null);
const titleElement = useTemplateRef<HTMLElement>("titleElement");

defineExpose({ focusTitle: () => focusElement(titleElement.value) });
</script>
