<template>
  <header>
    <h1 class="text-2xl font-semibold tracking-[-0.01em] outline-none" tabindex="-1">
      {{ title }}
    </h1>
    <p class="mt-1 text-muted-foreground">{{ description }}</p>
  </header>
</template>

<script lang="ts" setup>
defineProps<{ title: string; description: string }>();
</script>
