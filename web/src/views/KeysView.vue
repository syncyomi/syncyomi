<template>
  <PageHeader
    description="Devices that use the same key share one library."
    title="API keys"
  >
    <template #actions>
      <NewKeyDialog />
    </template>
  </PageHeader>
  <KeyList />
</template>

<script lang="ts" setup>
import PageHeader from "@/components/shell/PageHeader.vue";
import KeyList from "@/components/keys/KeyList.vue";
import NewKeyDialog from "@/components/keys/NewKeyDialog.vue";
</script>
