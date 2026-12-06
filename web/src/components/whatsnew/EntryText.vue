<template>
  <span class="break-words"
    ><template v-for="(segment, index) in segments" :key="index"
      ><code
        v-if="segment.kind === 'code'"
        class="rounded-sm bg-muted px-1 py-px font-mono text-[0.8125rem]"
        >{{ segment.value }}</code
      ><template v-else>{{ segment.value }}</template></template
    ></span
  >
</template>

<script lang="ts" setup>
import { computed } from "vue";
import { textSegments } from "./changelogModel";

const props = defineProps<{ text: string }>();

const segments = computed(() => textSegments(props.text));
</script>
