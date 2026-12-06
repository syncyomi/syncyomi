import { defineStore } from "pinia";
import { ref } from "vue";

const STORAGE_KEY = "sidebarOpen";

/** Browsers throw from localStorage when site data is blocked, so the sidebar then starts expanded. */
const readStoredOpen = (): boolean => {
  try {
    return localStorage.getItem(STORAGE_KEY) !== "false";
  } catch {
    return true;
  }
};

/** Browsers throw from localStorage when site data is blocked, so the choice then lasts only for this page load. */
const persistOpen = (open: boolean): void => {
  try {
    localStorage.setItem(STORAGE_KEY, String(open));
  } catch {
    return;
  }
};

export const useSidebarStore = defineStore("sidebar", () => {
  const open = ref(readStoredOpen());

  const setOpen = (next: boolean): void => {
    open.value = next;
    persistOpen(next);
  };

  return { open, setOpen };
});
