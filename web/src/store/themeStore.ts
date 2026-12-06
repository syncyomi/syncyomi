import { defineStore } from "pinia";
import { computed, ref, watch } from "vue";

export const THEME_PREFERENCES = ["light", "dark", "system"] as const;
export type ThemePreference = (typeof THEME_PREFERENCES)[number];
export type ResolvedTheme = Exclude<ThemePreference, "system">;

const STORAGE_KEY = "theme";
const DEFAULT_PREFERENCE: ThemePreference = "dark";
const DARK_SCHEME_QUERY = "(prefers-color-scheme: dark)";

const isThemePreference = (value: unknown): value is ThemePreference =>
  THEME_PREFERENCES.some((preference) => preference === value);

/** Browsers throw from localStorage when site data is blocked, so the theme then falls back to the default. */
const readStoredPreference = (): ThemePreference => {
  try {
    const stored = localStorage.getItem(STORAGE_KEY);
    return isThemePreference(stored) ? stored : DEFAULT_PREFERENCE;
  } catch {
    return DEFAULT_PREFERENCE;
  }
};

/** Browsers throw from localStorage when site data is blocked, so the choice then lasts only for this page load. */
const persistPreference = (preference: ThemePreference): boolean => {
  try {
    localStorage.setItem(STORAGE_KEY, preference);
    return true;
  } catch {
    return false;
  }
};

export const useThemeStore = defineStore("theme", () => {
  const preference = ref<ThemePreference>(readStoredPreference());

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

  const setPreference = (next: ThemePreference): void => {
    preference.value = next;
    persistPreference(next);
  };

  return { preference, resolved, setPreference };
});
