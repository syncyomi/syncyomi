<template>
  <a :href="href" rel="noopener noreferrer" target="_blank"
    ><slot /><span class="sr-only"> (opens in a new tab)</span></a
  >
</template>

<script lang="ts" setup>
defineProps<{ href: string }>();
</script>
