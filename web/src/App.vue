<template>
  <router-view />
  <Toaster :theme="themeStore.resolved" />
</template>

<script lang="ts" setup>
import { Toaster } from "@/components/ui/sonner";
import { useThemeStore } from "@/store/themeStore";
import "vue-sonner/style.css";

const themeStore = useThemeStore();
</script>
