<template>
  <div
    class="flex min-h-svh flex-col items-center justify-center gap-6 bg-background px-4 py-12 text-sm leading-normal text-foreground"
  >
    <div class="flex flex-col items-center gap-1 text-center">
      <span class="text-xl font-semibold">SyncYomi</span>
      <span class="text-muted-foreground">Your library, the same on every device.</span>
    </div>
    <main class="w-full max-w-[380px]">
      <Card class="gap-4 p-6">
        <CardHeader class="grid-rows-none px-0">
          <h1 class="text-xl font-semibold tracking-[-0.01em]">{{ title }}</h1>
          <CardDescription v-if="description">{{ description }}</CardDescription>
        </CardHeader>
        <CardContent class="flex flex-col gap-4 px-0">
          <slot />
        </CardContent>
        <CardFooter v-if="$slots.footer" class="px-0">
          <slot name="footer" />
        </CardFooter>
      </Card>
    </main>
  </div>
</template>

<script lang="ts" setup>
import { Card, CardContent, CardDescription, CardFooter, CardHeader } from "@/components/ui/card";

defineProps<{ title: string; description?: string }>();
</script>
