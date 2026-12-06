<template>
  <div
    class="flex min-h-svh flex-col items-center justify-center gap-6 bg-background px-4 py-12 text-sm leading-normal text-foreground"
  >
    <div class="flex flex-col items-center gap-1 text-center">
      <span class="text-xl font-semibold">SyncYomi</span>
      <span class="text-muted-foreground">Your library, the same on every device.</span>
    </div>
    <main
      class="flex w-full max-w-[380px] flex-col gap-4 rounded-[10px] border border-border bg-card p-6 text-card-foreground"
    >
      <h1 class="text-xl font-semibold tracking-[-0.01em]">{{ title }}</h1>
      <slot />
    </main>
  </div>
</template>

<script lang="ts" setup>
defineProps<{ title: string }>();
</script>
