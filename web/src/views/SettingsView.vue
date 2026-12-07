<template>
  <PageHeader description="Appearance, server details and sign-in methods." title="Settings" />
  <div class="grid w-full max-w-190 grid-cols-1 items-start gap-5 @6xl:max-w-none @6xl:grid-cols-2">
    <div class="flex min-w-0 flex-col gap-5">
      <AppearanceSettings />
      <ServerSettings />
    </div>
    <div class="flex min-w-0 flex-col gap-5">
      <PasswordSettings />
      <PasskeySettings />
    </div>
  </div>
</template>

<script lang="ts" setup>
import PageHeader from "@/components/shell/PageHeader.vue";
import AppearanceSettings from "@/components/settings/AppearanceSettings.vue";
import ServerSettings from "@/components/settings/ServerSettings.vue";
import PasswordSettings from "@/components/settings/PasswordSettings.vue";
import PasskeySettings from "@/components/settings/PasskeySettings.vue";
</script>
