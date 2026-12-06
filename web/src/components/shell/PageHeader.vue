<template>
  <header class="flex flex-wrap items-end gap-4">
    <div class="min-w-0 flex-[1_1_320px]">
      <h1 class="text-2xl font-semibold tracking-[-0.01em] outline-none" tabindex="-1">
        {{ title }}
      </h1>
      <p class="mt-1 text-muted-foreground">{{ description }}</p>
    </div>
    <slot name="actions" />
  </header>
</template>

<script lang="ts" setup>
defineProps<{ title: string; description: string }>();
</script>
