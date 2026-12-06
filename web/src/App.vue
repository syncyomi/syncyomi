<template>
  <v-app>
    <router-view />
    <Toaster :theme="themeStore.resolved" />
  </v-app>
</template>

<script lang="ts" setup>
import { watch } from "vue";
import { useTheme } from "vuetify";
import { Toaster } from "@/components/ui/sonner";
import { useThemeStore } from "@/store/themeStore";
import "vue-sonner/style.css";

const themeStore = useThemeStore();
const vuetifyTheme = useTheme();

watch(
  () => themeStore.resolved,
  (theme) => {
    vuetifyTheme.global.name.value = theme;
  },
  { immediate: true },
);
</script>
