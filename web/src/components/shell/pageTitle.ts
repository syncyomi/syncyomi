import type { InjectionKey, ShallowRef } from "vue";

export const PAGE_TITLE_TARGET: InjectionKey<Readonly<ShallowRef<HTMLElement | null>>> = Symbol("pageTitleTarget");
