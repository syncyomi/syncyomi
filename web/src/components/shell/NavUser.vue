<template>
  <SidebarMenu>
    <SidebarMenuItem>
      <DropdownMenu>
        <Tooltip :disabled="state !== 'collapsed' || isMobile">
          <TooltipTrigger as-child>
            <DropdownMenuTrigger as-child>
              <SidebarMenuButton
                :aria-label="username ? undefined : ACCOUNT_LABEL"
                class="data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground"
                size="lg"
              >
                <Avatar aria-hidden="true" class="rounded-lg">
                  <AvatarFallback :class="AVATAR_FALLBACK_CLASS">
                    <template v-if="initial">{{ initial }}</template><User v-else class="size-4" />
                  </AvatarFallback>
                </Avatar>
                <span class="grid min-w-0 flex-1 text-left leading-tight">
                  <span class="truncate font-medium">{{ username }}</span>
                  <span class="truncate text-xs text-muted-foreground"> Signed in</span>
                </span>
                <ChevronsUpDown aria-hidden="true" class="ml-auto size-4 text-muted-foreground" />
              </SidebarMenuButton>
            </DropdownMenuTrigger>
          </TooltipTrigger>
          <TooltipContent align="center" side="right">{{ username || ACCOUNT_LABEL }}</TooltipContent>
        </Tooltip>
        <DropdownMenuContent
          align="end"
          class="w-56 rounded-lg"
          :side="isMobile ? 'top' : 'right'"
          :side-offset="4"
        >
          <DropdownMenuLabel class="p-0 font-normal">
            <span class="flex items-center gap-2 px-1 py-1.5 text-left">
              <Avatar aria-hidden="true" class="rounded-lg">
                <AvatarFallback :class="AVATAR_FALLBACK_CLASS">
                  <template v-if="initial">{{ initial }}</template><User v-else class="size-4" />
                </AvatarFallback>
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
import { useRouter } from "vue-router";
import { useMutation } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { ChevronsUpDown, LogOut, User } from "@lucide/vue";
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
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";

const AVATAR_FALLBACK_CLASS = "rounded-lg bg-sidebar-accent text-sm font-semibold text-sidebar-accent-foreground";
const ACCOUNT_LABEL = "Account, signed in";
const ITEM_CLASS = "min-h-8 max-md:min-h-11 pointer-coarse:min-h-11";

const THEME_OPTIONS: readonly { value: ThemePreference; label: string }[] = [
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
  { value: "system", label: "System" },
];

const router = useRouter();
const authStore = useAuthStore();
const themeStore = useThemeStore();
const { isMobile, state } = useSidebar();
const themeLabelId = useId();

const username = computed(() => authStore.loggedInUser);
const initial = computed(() => username.value.charAt(0).toLocaleUpperCase());

const chooseTheme = (value: unknown) => {
  const preference = THEME_PREFERENCES.find((candidate) => candidate === value);
  if (preference) themeStore.setPreference(preference);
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
