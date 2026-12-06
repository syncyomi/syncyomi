<template>
  <PageHeader
    ref="header"
    description="Devices that use the same key share one library."
    title="API keys"
  >
    <template #actions>
      <NewKeyDialog />
    </template>
  </PageHeader>
  <KeyList :focus-key="linkedKey" @emptied="header?.focusTitle()" />
</template>

<script lang="ts" setup>
import { computed, useTemplateRef } from "vue";
import { useRoute } from "vue-router";
import PageHeader from "@/components/shell/PageHeader.vue";
import KeyList from "@/components/keys/KeyList.vue";
import NewKeyDialog from "@/components/keys/NewKeyDialog.vue";

const route = useRoute();
const header = useTemplateRef<InstanceType<typeof PageHeader>>("header");
const linkedKey = computed(() => (typeof route.query.key === "string" ? route.query.key : undefined));
</script>
