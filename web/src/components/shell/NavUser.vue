<template>
  <SidebarMenu>
    <SidebarMenuItem>
      <DropdownMenu>
        <DropdownMenuTrigger as-child>
          <SidebarMenuButton
            class="data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground"
            size="lg"
          >
            <Avatar aria-hidden="true" class="rounded-lg">
              <AvatarFallback :class="AVATAR_FALLBACK_CLASS">{{ initial }}</AvatarFallback>
            </Avatar>
            <span class="grid flex-1 text-left leading-tight">
              <span class="truncate font-medium">{{ username }}</span>
              <span class="truncate text-xs text-muted-foreground"> Signed in</span>
            </span>
            <ChevronsUpDown aria-hidden="true" class="ml-auto size-4 text-muted-foreground" />
          </SidebarMenuButton>
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align="end"
          class="w-56 rounded-lg"
          :side="isMobile ? 'top' : 'right'"
          :side-offset="4"
          @close-auto-focus="keepFocusAfterNavigation"
        >
          <DropdownMenuLabel class="p-0 font-normal">
            <span class="flex items-center gap-2 px-1 py-1.5 text-left">
              <Avatar aria-hidden="true" class="rounded-lg">
                <AvatarFallback :class="AVATAR_FALLBACK_CLASS">{{ initial }}</AvatarFallback>
              </Avatar>
              <span class="grid min-w-0 flex-1 leading-tight">
                <span class="truncate font-medium">{{ username }}</span>
                <span class="truncate text-xs text-muted-foreground"> Signed in</span>
              </span>
            </span>
          </DropdownMenuLabel>
          <DropdownMenuSeparator />
          <DropdownMenuLabel :id="themeLabelId" class="text-xs font-normal text-muted-foreground">Theme</DropdownMenuLabel>
          <DropdownMenuRadioGroup
            :aria-labelledby="themeLabelId"
            :model-value="themeStore.preference"
            @update:model-value="chooseTheme"
          >
            <DropdownMenuRadioItem
              v-for="option in THEME_OPTIONS"
              :key="option.value"
              :class="ITEM_CLASS"
              :value="option.value"
            >
              {{ option.label }}
            </DropdownMenuRadioItem>
          </DropdownMenuRadioGroup>
          <DropdownMenuSeparator />
          <DropdownMenuItem v-for="link in LINKS" :key="link.name" as-child :class="ITEM_CLASS" @select="followLink">
            <RouterLink :to="{ name: link.name }">
              <component :is="link.icon" aria-hidden="true" />
              {{ link.label }}
            </RouterLink>
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem :class="ITEM_CLASS" :disabled="signOut.isPending.value" @select="signOut.mutate()">
            <LogOut aria-hidden="true" />
            Sign out
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </SidebarMenuItem>
  </SidebarMenu>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import { RouterLink, useRouter } from "vue-router";
import { useMutation } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { ChevronsUpDown, LogOut, Settings, Sparkles } from "@lucide/vue";
import { APIClient } from "@/api/APIClient";
import { useAuthStore } from "@/store/auth/authStore";
import { THEME_PREFERENCES, type ThemePreference, useThemeStore } from "@/store/themeStore";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { SidebarMenu, SidebarMenuButton, SidebarMenuItem, useSidebar } from "@/components/ui/sidebar";

const AVATAR_FALLBACK_CLASS = "rounded-lg bg-sidebar-accent text-sm font-semibold text-sidebar-accent-foreground";
const ITEM_CLASS = "min-h-8 max-md:min-h-11 pointer-coarse:min-h-11";

const THEME_OPTIONS: readonly { value: ThemePreference; label: string }[] = [
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
  { value: "system", label: "System" },
];

const LINKS = [
  { name: "Settings", label: "Settings", icon: Settings },
  { name: "WhatsNew", label: "What's new", icon: Sparkles },
] as const;

const emit = defineEmits<{ navigate: [] }>();

const router = useRouter();
const authStore = useAuthStore();
const themeStore = useThemeStore();
const { isMobile } = useSidebar();
const themeLabelId = useId();

const username = computed(() => authStore.loggedInUser);
const initial = computed(() => username.value.charAt(0).toLocaleUpperCase());

let followedLink = false;

const chooseTheme = (value: unknown) => {
  const preference = THEME_PREFERENCES.find((candidate) => candidate === value);
  if (preference) themeStore.setPreference(preference);
};

const followLink = () => {
  followedLink = true;
  emit("navigate");
};

const keepFocusAfterNavigation = (event: Event) => {
  if (!followedLink) return;
  followedLink = false;
  event.preventDefault();
};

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
