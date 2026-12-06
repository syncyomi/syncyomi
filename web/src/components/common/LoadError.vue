<template>
  <Alert>
    <AlertTitle class="line-clamp-none">{{ message }}</AlertTitle>
    <AlertDescription class="mt-2">
      <Button class="min-h-11" variant="outline" @click="emit('retry')">Try again</Button>
    </AlertDescription>
  </Alert>
</template>

<script lang="ts" setup>
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";

defineProps<{ message: string }>();
const emit = defineEmits<{ retry: [] }>();
</script>
