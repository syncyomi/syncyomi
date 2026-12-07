import { defineStore } from "pinia";
import { computed, ref, watch } from "vue";
import { toast } from "vue-sonner";
import { APIClient } from "@/api/APIClient";

export const THEME_PREFERENCES = ["light", "dark", "system"] as const;
export type ThemePreference = (typeof THEME_PREFERENCES)[number];
export type ResolvedTheme = Exclude<ThemePreference, "system">;

export interface ThemeSwatch {
  readonly background: string;
  readonly sidebar: string;
  readonly card: string;
  readonly border: string;
  readonly foreground: string;
  readonly mutedForeground: string;
  readonly primary: string;
}

export interface ThemeStyle {
  readonly radius: string;
  readonly bodyFont: string;
  readonly headingFont: string;
  readonly headingWeight: string;
  readonly headingTracking: string;
  readonly iconStroke: string;
  readonly spacing: string;
  readonly shadowXs: string;
  readonly shadowSm: string;
  readonly shadowMd: string;
  readonly shadowLg: string;
}

interface ColorThemeDefinition {
  readonly id: string;
  readonly name: string;
  readonly style: ThemeStyle;
  readonly swatches: Readonly<Record<ResolvedTheme, ThemeSwatch>>;
}

const sans = (family: string): string => `"${family}", ui-sans-serif, system-ui, sans-serif`;
const serif = (family: string): string => `"${family}", ui-serif, Georgia, serif`;

const FLAT_SHADOW = "0 0 #0000";
const DEFAULT_SHADOWS = {
  shadowXs: "0 1px 2px 0 #0000000d",
  shadowSm: "0 1px 3px 0 #0000001a, 0 1px 2px -1px #0000001a",
  shadowMd: "0 4px 6px -1px #0000001a, 0 2px 4px -2px #0000001a",
  shadowLg: "0 10px 15px -3px #0000001a, 0 4px 6px -4px #0000001a",
} as const;
const SOFT_SHADOW = "0 2px 6px -1px #0000000f, 0 12px 32px -8px #0000001f";
const ROOMY_SPACING = "0.265rem";
const DEFAULT_SPACING = "0.25rem";

export const COLOR_THEMES = [
  {
    id: "syncyomi",
    name: "SyncYomi",
    style: {
      radius: "0.5rem",
      bodyFont: sans("Inter Variable"),
      headingFont: sans("Inter Variable"),
      headingWeight: "600",
      headingTracking: "normal",
      iconStroke: "2",
      spacing: DEFAULT_SPACING,
      ...DEFAULT_SHADOWS,
    },
    swatches: {
      light: {
        background: "#fafafa",
        sidebar: "#f4f4f5",
        card: "#ffffff",
        border: "#e4e4e7",
        foreground: "#09090b",
        mutedForeground: "#52525b",
        primary: "#2563eb",
      },
      dark: {
        background: "#0a0a0a",
        sidebar: "#0f0f10",
        card: "#171717",
        border: "#27272a",
        foreground: "#fafafa",
        mutedForeground: "#a1a1aa",
        primary: "#2563eb",
      },
    },
  },
  {
    id: "sakura",
    name: "Sakura",
    style: {
      radius: "0.875rem",
      bodyFont: sans("Nunito Variable"),
      headingFont: sans("Nunito Variable"),
      headingWeight: "700",
      headingTracking: "normal",
      iconStroke: "2",
      spacing: ROOMY_SPACING,
      shadowXs: DEFAULT_SHADOWS.shadowXs,
      shadowSm: SOFT_SHADOW,
      shadowMd: SOFT_SHADOW,
      shadowLg: SOFT_SHADOW,
    },
    swatches: {
      light: {
        background: "#fbf9fc",
        sidebar: "#f4f1f5",
        card: "#ffffff",
        border: "#e5e1e6",
        foreground: "#100c10",
        mutedForeground: "#766678",
        primary: "#c1003a",
      },
      dark: {
        background: "#0c090c",
        sidebar: "#120f12",
        card: "#1d161e",
        border: "#2d252e",
        foreground: "#fbf9fb",
        mutedForeground: "#a89ea9",
        primary: "#a30037",
      },
    },
  },
  {
    id: "matcha",
    name: "Matcha",
    style: {
      radius: "0.625rem",
      bodyFont: sans("DM Sans Variable"),
      headingFont: sans("DM Sans Variable"),
      headingWeight: "600",
      headingTracking: "normal",
      iconStroke: "1.75",
      spacing: DEFAULT_SPACING,
      ...DEFAULT_SHADOWS,
    },
    swatches: {
      light: {
        background: "#fafaf7",
        sidebar: "#f3f3ee",
        card: "#ffffff",
        border: "#e3e3dd",
        foreground: "#0e0e08",
        mutedForeground: "#6d6d59",
        primary: "#007857",
      },
      dark: {
        background: "#0c0c09",
        sidebar: "#12120f",
        card: "#1d1d16",
        border: "#2d2d25",
        foreground: "#fafaf8",
        mutedForeground: "#abab9c",
        primary: "#005f46",
      },
    },
  },
  {
    id: "ember",
    name: "Ember",
    style: {
      radius: "0.375rem",
      bodyFont: sans("Inter Variable"),
      headingFont: serif("Fraunces Variable"),
      headingWeight: "600",
      headingTracking: "-0.01em",
      iconStroke: "2",
      spacing: DEFAULT_SPACING,
      ...DEFAULT_SHADOWS,
      shadowXs: FLAT_SHADOW,
      shadowSm: FLAT_SHADOW,
    },
    swatches: {
      light: {
        background: "#fdf9f8",
        sidebar: "#f6f1ef",
        card: "#ffffff",
        border: "#e8e1df",
        foreground: "#120c09",
        mutedForeground: "#786963",
        primary: "#c43e01",
      },
      dark: {
        background: "#0c0a09",
        sidebar: "#12100f",
        card: "#1d1816",
        border: "#2d2725",
        foreground: "#fcf9f8",
        mutedForeground: "#aba09c",
        primary: "#9f2d00",
      },
    },
  },
  {
    id: "tide",
    name: "Tide",
    style: {
      radius: "0.75rem",
      bodyFont: sans("Geist Variable"),
      headingFont: sans("Geist Variable"),
      headingWeight: "600",
      headingTracking: "-0.015em",
      iconStroke: "1.5",
      spacing: ROOMY_SPACING,
      ...DEFAULT_SHADOWS,
      shadowSm: "0 1px 2px 0 #0000000d, 0 4px 12px -2px #00000014",
    },
    swatches: {
      light: {
        background: "#f7fbfc",
        sidebar: "#eef4f5",
        card: "#ffffff",
        border: "#dde4e6",
        foreground: "#070f10",
        mutedForeground: "#5e6f73",
        primary: "#007491",
      },
      dark: {
        background: "#090b0c",
        sidebar: "#0f1113",
        card: "#161b1d",
        border: "#262b2d",
        foreground: "#f8fbfb",
        mutedForeground: "#9ca8ab",
        primary: "#005f78",
      },
    },
  },
  {
    id: "dusk",
    name: "Dusk",
    style: {
      radius: "0.125rem",
      bodyFont: sans("Inter Variable"),
      headingFont: sans("Space Grotesk Variable"),
      headingWeight: "500",
      headingTracking: "-0.02em",
      iconStroke: "1.75",
      spacing: DEFAULT_SPACING,
      shadowXs: FLAT_SHADOW,
      shadowSm: FLAT_SHADOW,
      shadowMd: FLAT_SHADOW,
      shadowLg: FLAT_SHADOW,
    },
    swatches: {
      light: {
        background: "#fafafd",
        sidebar: "#f2f2f6",
        card: "#ffffff",
        border: "#e2e2e8",
        foreground: "#0d0d12",
        mutedForeground: "#6b6b76",
        primary: "#7008e7",
      },
      dark: {
        background: "#09090b",
        sidebar: "#0f0f12",
        card: "#18181b",
        border: "#27272b",
        foreground: "#fafafc",
        mutedForeground: "#9f9fa9",
        primary: "#5d0ec0",
      },
    },
  },
] as const satisfies readonly ColorThemeDefinition[];

export type ColorTheme = (typeof COLOR_THEMES)[number];
export type ColorThemeId = ColorTheme["id"];

const STORAGE_KEY = "theme";
const COLOR_THEME_STORAGE_KEY = "color-theme";
const DEFAULT_PREFERENCE: ThemePreference = "dark";
const DEFAULT_COLOR_THEME: ColorThemeId = "syncyomi";
const DARK_SCHEME_QUERY = "(prefers-color-scheme: dark)";
const SAVE_FAILED = "Could not save your theme. It will stay in this browser.";

type AccountField = keyof AccountPreferences;

const isThemePreference = (value: unknown): value is ThemePreference =>
  THEME_PREFERENCES.some((preference) => preference === value);

export const isColorThemeId = (value: unknown): value is ColorThemeId =>
  COLOR_THEMES.some((theme) => theme.id === value);

/** Browsers throw from localStorage when site data is blocked, so there is then no stored choice. */
const readStored = <T extends string>(key: string, isValid: (value: unknown) => value is T): T | undefined => {
  try {
    const stored = localStorage.getItem(key);
    return isValid(stored) ? stored : undefined;
  } catch {
    return undefined;
  }
};

/** Browsers throw from localStorage when site data is blocked, so the choice then lasts only for this page load. */
const persist = (key: string, value: string): boolean => {
  try {
    localStorage.setItem(key, value);
    return true;
  } catch {
    return false;
  }
};

export const useThemeStore = defineStore("theme", () => {
  const storedPreference = readStored(STORAGE_KEY, isThemePreference);
  const storedColorTheme = readStored(COLOR_THEME_STORAGE_KEY, isColorThemeId);
  const preference = ref<ThemePreference>(storedPreference ?? DEFAULT_PREFERENCE);
  const colorTheme = ref<ColorThemeId>(storedColorTheme ?? DEFAULT_COLOR_THEME);
  const chosenInThisBrowser: Record<AccountField, boolean> = {
    color_theme: storedColorTheme !== undefined,
    mode: storedPreference !== undefined,
  };
  const choicesMade: Record<AccountField, number> = { color_theme: 0, mode: 0 };
  let linkedAccount: symbol | null = null;

  const darkSchemeQuery = window.matchMedia(DARK_SCHEME_QUERY);
  const systemPrefersDark = ref(darkSchemeQuery.matches);
  darkSchemeQuery.addEventListener("change", (event) => {
    systemPrefersDark.value = event.matches;
  });

  const resolved = computed<ResolvedTheme>(() => {
    if (preference.value !== "system") return preference.value;
    return systemPrefersDark.value ? "dark" : "light";
  });

  watch(
    resolved,
    (theme) => {
      document.documentElement.classList.toggle("dark", theme === "dark");
    },
    { immediate: true },
  );

  watch(
    colorTheme,
    (theme) => {
      if (theme === DEFAULT_COLOR_THEME) delete document.documentElement.dataset.theme;
      else document.documentElement.dataset.theme = theme;
    },
    { immediate: true },
  );

  const applyPreference = (next: ThemePreference): void => {
    preference.value = next;
    persist(STORAGE_KEY, next);
  };

  const applyColorTheme = (next: ColorThemeId): void => {
    colorTheme.value = next;
    persist(COLOR_THEME_STORAGE_KEY, next);
  };

  const saveToAccount = (field: AccountField, value: string): void => {
    chosenInThisBrowser[field] = true;
    choicesMade[field] += 1;
    if (!linkedAccount) return;
    APIClient.preferences.update({ [field]: value }).catch(() => {
      toast.error(SAVE_FAILED, { id: SAVE_FAILED });
    });
  };

  const setPreference = (next: ThemePreference): void => {
    applyPreference(next);
    saveToAccount("mode", next);
  };

  const setColorTheme = (next: ColorThemeId): void => {
    applyColorTheme(next);
    saveToAccount("color_theme", next);
  };

  const linkAccount = async (): Promise<void> => {
    if (linkedAccount) return;
    const account = Symbol("account");
    linkedAccount = account;
    const choicesBefore = { ...choicesMade };
    let stored: AccountPreferences;
    try {
      stored = await APIClient.preferences.get();
    } catch {
      return;
    }
    if (linkedAccount !== account) return;

    const unchanged = (field: AccountField): boolean => choicesMade[field] === choicesBefore[field];
    const seed: Partial<AccountPreferences> = {};
    if (unchanged("color_theme")) {
      if (isColorThemeId(stored.color_theme)) applyColorTheme(stored.color_theme);
      else if (stored.color_theme === "" && chosenInThisBrowser.color_theme) seed.color_theme = colorTheme.value;
    }
    if (unchanged("mode")) {
      if (isThemePreference(stored.mode)) applyPreference(stored.mode);
      else if (stored.mode === "" && chosenInThisBrowser.mode) seed.mode = preference.value;
    }
    if (Object.keys(seed).length > 0) APIClient.preferences.update(seed).catch(() => undefined);
  };

  const unlinkAccount = (): void => {
    linkedAccount = null;
  };

  return { preference, resolved, setPreference, colorTheme, setColorTheme, linkAccount, unlinkAccount };
});
