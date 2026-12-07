<template>
  <router-view />
  <Toaster :theme="themeStore.resolved" />
</template>

<script lang="ts" setup>
import { watch } from "vue";
import { Toaster } from "@/components/ui/sonner";
import { useAuthStore } from "@/store/auth/authStore";
import { useThemeStore } from "@/store/themeStore";
import "vue-sonner/style.css";

const authStore = useAuthStore();
const themeStore = useThemeStore();

watch(
  () => authStore.isAuthenticated,
  (signedIn) => {
    if (signedIn) void themeStore.linkAccount();
    else themeStore.unlinkAccount();
  },
  { immediate: true },
);
</script>
