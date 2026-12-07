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
          <DropdownMenuLabel :id="modeLabelId" class="text-xs font-normal text-muted-foreground">Mode</DropdownMenuLabel>
          <DropdownMenuRadioGroup
            :aria-labelledby="modeLabelId"
            :model-value="themeStore.preference"
            @update:model-value="chooseMode"
          >
            <DropdownMenuRadioItem
              v-for="option in MODE_OPTIONS"
              :key="option.value"
              :class="ITEM_CLASS"
              :value="option.value"
            >
              {{ option.label }}
            </DropdownMenuRadioItem>
          </DropdownMenuRadioGroup>
          <DropdownMenuSub>
            <DropdownMenuSubTrigger :class="ITEM_CLASS">Theme</DropdownMenuSubTrigger>
            <DropdownMenuSubContent class="w-44 rounded-lg">
              <DropdownMenuRadioGroup :model-value="themeStore.colorTheme" @update:model-value="chooseColorTheme">
                <DropdownMenuRadioItem
                  v-for="theme in COLOR_THEMES"
                  :key="theme.id"
                  :class="ITEM_CLASS"
                  :value="theme.id"
                >
                  <span
                    aria-hidden="true"
                    class="size-3 shrink-0 rounded-full"
                    data-theme-dot
                    :style="{ backgroundColor: theme.swatches[themeStore.resolved].primary }"
                  />
                  {{ theme.name }}
                </DropdownMenuRadioItem>
              </DropdownMenuRadioGroup>
            </DropdownMenuSubContent>
          </DropdownMenuSub>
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
import {
  COLOR_THEMES,
  isColorThemeId,
  THEME_PREFERENCES,
  type ThemePreference,
  useThemeStore,
} from "@/store/themeStore";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { SidebarMenu, SidebarMenuButton, SidebarMenuItem, useSidebar } from "@/components/ui/sidebar";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";

const AVATAR_FALLBACK_CLASS = "rounded-lg bg-sidebar-accent text-sm font-semibold text-sidebar-accent-foreground";
const ACCOUNT_LABEL = "Account, signed in";
const ITEM_CLASS = "min-h-8 max-md:min-h-11 pointer-coarse:min-h-11";

const MODE_OPTIONS: readonly { value: ThemePreference; label: string }[] = [
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
  { value: "system", label: "System" },
];

const router = useRouter();
const authStore = useAuthStore();
const themeStore = useThemeStore();
const { isMobile, state } = useSidebar();
const modeLabelId = useId();

const username = computed(() => authStore.loggedInUser);
const initial = computed(() => username.value.charAt(0).toLocaleUpperCase());

const chooseMode = (value: unknown) => {
  const preference = THEME_PREFERENCES.find((candidate) => candidate === value);
  if (preference) themeStore.setPreference(preference);
};

const chooseColorTheme = (value: unknown) => {
  if (isColorThemeId(value)) themeStore.setColorTheme(value);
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
