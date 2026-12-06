<template>
  <PageHeader description="The server itself and how you sign in to it." title="Settings" />
  <div class="flex w-full max-w-190 flex-col gap-5">
    <ServerSettings />
    <PasswordSettings />
    <PasskeySettings />
  </div>
</template>

<script lang="ts" setup>
import PageHeader from "@/components/shell/PageHeader.vue";
import ServerSettings from "@/components/settings/ServerSettings.vue";
import PasswordSettings from "@/components/settings/PasswordSettings.vue";
import PasskeySettings from "@/components/settings/PasskeySettings.vue";
</script>
