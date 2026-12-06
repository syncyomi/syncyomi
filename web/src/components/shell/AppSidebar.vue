<template>
  <div class="flex h-full flex-col gap-1 px-3 py-4">
    <div class="flex flex-col px-3 pt-2 pb-4">
      <span class="text-base font-semibold">SyncYomi</span>
      <span v-if="serverVersion" class="text-[13px] text-muted-foreground">
        {{ serverVersion }}
      </span>
    </div>

    <nav aria-label="Main">
      <ul class="flex flex-col gap-0.5">
        <li v-for="link in NAV_LINKS" :key="link.name">
          <RouterLink
            :to="{ name: link.name }"
            class="flex min-h-11 items-center rounded-md px-3 font-medium text-muted-foreground transition-colors duration-150 hover:bg-sidebar-accent hover:text-sidebar-accent-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring aria-[current=page]:bg-sidebar-accent aria-[current=page]:font-semibold aria-[current=page]:text-sidebar-accent-foreground"
            @click="emit('navigate')"
          >
            {{ link.label }}
          </RouterLink>
        </li>
      </ul>
    </nav>

    <div class="mt-auto flex flex-col gap-3 pt-6">
      <ThemeControl />
      <div class="flex items-center gap-2 border-t border-sidebar-border p-3 pr-0">
        <span class="min-w-0 grow truncate text-sidebar-foreground/85">
          {{ authStore.loggedInUser }}
        </span>
        <Button
          class="min-h-11 px-3 text-sm text-muted-foreground transition-colors duration-150 hover:bg-sidebar-accent hover:text-sidebar-accent-foreground focus-visible:ring-0 focus-visible:outline-solid focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring active:bg-sidebar-accent dark:hover:bg-sidebar-accent"
          :disabled="signOut.isPending.value"
          type="button"
          variant="ghost"
          @click="signOut.mutate()"
        >
          Sign out
        </Button>
      </div>
    </div>
  </div>
</template>

<script lang="ts" setup>
import { computed } from "vue";
import { RouterLink, useRouter } from "vue-router";
import { useMutation, useQuery } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { APIClient } from "@/api/APIClient";
import { useAuthStore } from "@/store/auth/authStore";
import { Button } from "@/components/ui/button";
import ThemeControl from "@/components/shell/ThemeControl.vue";

const NAV_LINKS = [
  { name: "Keys", label: "API keys" },
  { name: "Logs", label: "Logs" },
  { name: "Notifications", label: "Notifications" },
  { name: "Settings", label: "Settings" },
] as const;

const RELEASE_VERSION = /^\d/;

const emit = defineEmits<{ navigate: [] }>();

const router = useRouter();
const authStore = useAuthStore();

const { data: config } = useQuery({
  queryKey: ["config"],
  queryFn: () => APIClient.config.get(),
  retry: false,
  refetchOnWindowFocus: false,
});

const serverVersion = computed(() => {
  const version = config.value?.version;
  if (!version) return "";
  return RELEASE_VERSION.test(version) ? `v${version}` : version;
});

const signOut = useMutation({
  mutationFn: () => APIClient.auth.logout(),
  onSuccess: async () => {
    authStore.logout();
    await router.push({ name: "Login" });
  },
  onError: () => {
    toast.error("Could not sign out. Try again.");
  },
});
</script>
