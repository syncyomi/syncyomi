<template>
  <section :aria-labelledby="headingId">
    <Card class="gap-0 py-0">
      <CardHeader class="gap-0.5 px-4 pt-4 pb-3 sm:px-5">
        <h2 :id="headingId" class="text-base font-semibold">Appearance</h2>
        <CardDescription class="text-[0.8125rem]">Saved to your account.</CardDescription>
      </CardHeader>

      <CardContent class="@container flex flex-col gap-5 border-t px-4 py-4 sm:px-5">
        <div class="flex flex-col gap-2">
          <FieldTitle :id="modeLabelId">Mode</FieldTitle>
          <ToggleGroup
            :aria-labelledby="modeLabelId"
            :model-value="themeStore.preference"
            type="single"
            variant="outline"
            @update:model-value="chooseMode"
          >
            <ToggleGroupItem
              v-for="option in MODE_OPTIONS"
              :key="option.value"
              class="px-3.5 text-muted-foreground"
              :value="option.value"
            >
              {{ option.label }}
            </ToggleGroupItem>
          </ToggleGroup>
        </div>

        <div class="flex flex-col gap-2">
          <FieldTitle :id="themeLabelId">Theme</FieldTitle>
          <RadioGroup
            :aria-labelledby="themeLabelId"
            class="grid-cols-2 gap-3 @sm:grid-cols-3 @3xl:grid-cols-6"
            :model-value="themeStore.colorTheme"
            @update:model-value="chooseColorTheme"
          >
            <div
              v-for="theme in COLOR_THEMES"
              :key="theme.id"
              class="relative flex min-h-11 min-w-0 flex-col gap-2 rounded-lg border bg-card p-2 has-data-[state=checked]:border-ring has-data-[state=checked]:ring-1 has-data-[state=checked]:ring-ring"
            >
              <span
                aria-hidden="true"
                class="flex h-16 overflow-hidden border"
                data-theme-preview
                :style="{
                  backgroundColor: swatchOf(theme).background,
                  borderColor: swatchOf(theme).border,
                  borderRadius: theme.style.radius,
                }"
              >
                <span
                  class="w-1/4 shrink-0 border-e"
                  :style="{ backgroundColor: swatchOf(theme).sidebar, borderColor: swatchOf(theme).border }"
                />
                <span class="flex min-w-0 flex-1 flex-col justify-between gap-1.5 p-1.5">
                  <span
                    class="flex flex-col gap-1 border p-1.5"
                    data-preview-card
                    :style="{
                      backgroundColor: swatchOf(theme).card,
                      borderColor: swatchOf(theme).border,
                      borderRadius: halfRadius(theme),
                      boxShadow: theme.style.shadowSm,
                    }"
                  >
                    <span class="h-1 w-3/4 rounded-full" :style="{ backgroundColor: swatchOf(theme).foreground }" />
                    <span class="h-1 w-1/2 rounded-full" :style="{ backgroundColor: swatchOf(theme).mutedForeground }" />
                  </span>
                  <span
                    class="h-2 w-6"
                    :style="{ backgroundColor: swatchOf(theme).primary, borderRadius: halfRadius(theme) }"
                  />
                </span>
              </span>
              <span
                :id="nameId(theme.id)"
                aria-hidden="true"
                class="truncate px-0.5 text-sm"
                :style="{
                  fontFamily: theme.style.headingFont,
                  fontWeight: theme.style.headingWeight,
                  letterSpacing: theme.style.headingTracking,
                }"
              >
                {{ theme.name }}
              </span>
              <RadioGroupItem
                :aria-labelledby="nameId(theme.id)"
                class="absolute inset-0 flex aspect-auto size-auto items-start justify-end rounded-lg border-0 bg-transparent p-1 shadow-none focus-visible:ring-0 focus-visible:outline-2 focus-visible:outline-solid focus-visible:outline-offset-4 focus-visible:outline-ring dark:bg-transparent"
                :value="theme.id"
              >
                <span class="flex size-5 items-center justify-center rounded-full bg-primary text-primary-foreground">
                  <Check aria-hidden="true" class="size-3.5" />
                </span>
              </RadioGroupItem>
            </div>
          </RadioGroup>
        </div>
      </CardContent>
    </Card>
  </section>
</template>

<script lang="ts" setup>
import { useId } from "vue";
import { Check } from "@lucide/vue";
import {
  COLOR_THEMES,
  type ColorTheme,
  type ColorThemeId,
  isColorThemeId,
  THEME_PREFERENCES,
  type ThemePreference,
  type ThemeSwatch,
  useThemeStore,
} from "@/store/themeStore";
import { Card, CardContent, CardDescription, CardHeader } from "@/components/ui/card";
import { FieldTitle } from "@/components/ui/field";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";

const MODE_OPTIONS: readonly { value: ThemePreference; label: string }[] = [
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
  { value: "system", label: "System" },
];

const themeStore = useThemeStore();
const headingId = useId();
const modeLabelId = useId();
const themeLabelId = useId();

const nameId = (id: ColorThemeId): string => `${themeLabelId}-${id}`;

const swatchOf = (theme: ColorTheme): ThemeSwatch => theme.swatches[themeStore.resolved];

const halfRadius = (theme: ColorTheme): string => `calc(${theme.style.radius} / 2)`;

const chooseMode = (value: unknown) => {
  const preference = THEME_PREFERENCES.find((candidate) => candidate === value);
  if (preference) themeStore.setPreference(preference);
};

const chooseColorTheme = (value: unknown) => {
  if (isColorThemeId(value)) themeStore.setColorTheme(value);
};
</script>
