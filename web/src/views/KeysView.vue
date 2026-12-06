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
  <KeyList @emptied="header?.focusTitle()" />
</template>

<script lang="ts" setup>
import { useTemplateRef } from "vue";
import PageHeader from "@/components/shell/PageHeader.vue";
import KeyList from "@/components/keys/KeyList.vue";
import NewKeyDialog from "@/components/keys/NewKeyDialog.vue";

const header = useTemplateRef<InstanceType<typeof PageHeader>>("header");
</script>
