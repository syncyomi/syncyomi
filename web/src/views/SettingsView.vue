<template>
  <PageHeader
    description="The server itself and how you sign in to it."
    title="Settings"
  />
  <ApplicationSettings />
  <PasswordSettings />
  <PasskeySettings />
</template>

<script lang="ts" setup>
import PageHeader from "@/components/shell/PageHeader.vue";
import ApplicationSettings from "@/components/settings/ApplicationSettings.vue";
import PasswordSettings from "@/components/settings/PasswordSettings.vue";
import PasskeySettings from "@/components/settings/PasskeySettings.vue";
</script>
